package constructor

import (
	"testing"

	"github.com/coroot/coroot/db"
	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/exp/maps"
)

// loadedMetrics keeps only the labels the queries ask for, as the cache does.
type loadedMetrics map[string][]*model.MetricValues

func (ms loadedMetrics) add(t *testing.T, queryName string, value float32, labels model.Labels) {
	for _, q := range QUERIES {
		if q.Name != queryName {
			continue
		}
		ls := model.Labels{}
		for k, v := range labels {
			if q.Labels.Has(k) {
				ls[k] = v
			}
		}
		values := timeseries.NewWithData(0, 15, []float32{value, value})
		ms[queryName] = append(ms[queryName], &model.MetricValues{Labels: ls, Values: values})
		return
	}
	t.Fatalf("no query %q", queryName)
}

func (ms loadedMetrics) addPod(t *testing.T, name, ip, ownerKind, owner string, labels model.Labels) {
	ms.add(t, "kube_pod_info", 1, model.Labels{
		"uid": name, "namespace": "ns", "pod": name, "pod_ip": ip, "created_by_kind": ownerKind, "created_by_name": owner,
	})
	ls := model.Labels{"uid": name}
	for k, v := range labels {
		ls[k] = v
	}
	ms.add(t, "kube_pod_labels", 1, ls)
}

func loadTestWorld(ms loadedMetrics, listens map[string]model.Listen) *model.World {
	c := &Constructor{}
	project := &db.Project{Id: "p"}
	w := model.NewWorld(0, 15, 15, 15)
	c.loadKubernetesMetadata(w, ms, map[string]*model.Service{}, project)
	for _, app := range w.Applications {
		for _, i := range app.Instances {
			if l, ok := listens[i.Name]; ok {
				i.TcpListens[l] = true
			}
		}
	}
	enrichInstances(w, ms, nil, nil, nil)
	c.joinDBClusterComponents(w, project)
	return w
}

func applicationIds(w *model.World) []string {
	var res []string
	for _, id := range maps.Keys(w.Applications) {
		res = append(res, id.String())
	}
	return res
}

func TestStrimziClusterIsOneApplication(t *testing.T) {
	ms := loadedMetrics{}
	broker := model.Labels{"label_strimzi_io_cluster": "one-92hm", "label_strimzi_io_broker_role": "true"}
	other := model.Labels{"label_strimzi_io_cluster": "one-92hm"}
	ms.addPod(t, "one-92hm-a-0", "10.0.0.1", "StrimziPodSet", "one-92hm-a", broker)
	ms.addPod(t, "one-92hm-b-1", "10.0.0.2", "StrimziPodSet", "one-92hm-b", broker)
	ms.addPod(t, "one-92hm-entity-operator-5d8f7c9b6d-x2x4z", "10.0.0.3", "ReplicaSet", "one-92hm-entity-operator-5d8f7c9b6d", other)
	ms.addPod(t, "one-92hm-kafka-exporter-7c6b5d4f8-q9w8e", "10.0.0.4", "ReplicaSet", "one-92hm-kafka-exporter-7c6b5d4f8", other)
	ms.add(t, "kafka_up", 1, model.Labels{"address": "10.0.0.1:9092"})
	ms.add(t, "kafka_up", 0, model.Labels{"address": "10.0.0.2:9092"})
	ms.add(t, "kafka_topic_messages_total", 7, model.Labels{"address": "10.0.0.1:9092", "topic": "orders"})
	ms.add(t, "kafka_consumer_group_lag", 3, model.Labels{"address": "10.0.0.1:9092", "group": "g", "topic": "orders"})
	// A group that has just emptied is there in both states.
	ms.add(t, "kafka_consumer_group_members", 2, model.Labels{"address": "10.0.0.1:9092", "group": "g", "state": "Stable"})
	ms.add(t, "kafka_consumer_group_members", 0, model.Labels{"address": "10.0.0.1:9092", "group": "g", "state": "Empty"})

	w := loadTestWorld(ms, map[string]model.Listen{
		"one-92hm-a-0": {IP: "10.0.0.1", Port: "9092"},
		"one-92hm-b-1": {IP: "10.0.0.2", Port: "9092"},
	})

	assert.ElementsMatch(t, []string{
		"p:ns:DatabaseCluster:one-92hm",
		"p:ns:Deployment:one-92hm-entity-operator",
		"p:ns:Deployment:one-92hm-kafka-exporter",
	}, applicationIds(w))

	app := w.GetApplication(model.NewApplicationId("p", "ns", model.ApplicationKindDatabaseCluster, "one-92hm"))
	require.Len(t, app.Instances, 2)
	// Nothing but the metrics says what the containers run.
	assert.Equal(t, model.ApplicationTypeKafka, app.ApplicationType())
	assert.Equal(t, model.AuditReportKafka, app.ApplicationType().AuditReport())
	assert.Equal(t, "kafka", app.Labels()["queue"])
	for _, i := range app.Instances {
		if i.Name != "one-92hm-a-0" {
			assert.False(t, i.Kafka.IsUp())
			continue
		}
		assert.True(t, i.Kafka.IsUp())
		assert.Equal(t, float32(7), i.Kafka.TopicMessages["orders"].Last())
		assert.Equal(t, float32(3), i.Kafka.GroupLag[model.KafkaGroupTopic{Group: "g", Topic: "orders"}].Last())
		assert.Equal(t, float32(2), i.Kafka.GroupMembers["g"].Last())
	}
}

func TestRabbitmqKeepsItsStatefulSet(t *testing.T) {
	ms := loadedMetrics{}
	labels := model.Labels{
		"label_app_kubernetes_io_name":      "rone-3iha",
		"label_app_kubernetes_io_component": "rabbitmq",
		"label_app_kubernetes_io_part_of":   "rabbitmq",
	}
	ms.addPod(t, "rone-3iha-server-0", "10.0.0.1", "StatefulSet", "rone-3iha-server", labels)
	ms.addPod(t, "rone-3iha-server-1", "10.0.0.2", "StatefulSet", "rone-3iha-server", labels)
	node := func(extra model.Labels) model.Labels {
		extra["address"] = "10.0.0.1:15692"
		return extra
	}
	ms.add(t, "rabbitmq_up", 1, node(model.Labels{}))
	ms.add(t, "rabbitmq_node_alarm", 1, node(model.Labels{"alarm": "disk"}))
	ms.add(t, "rabbitmq_messages_unroutable_total", 2, node(model.Labels{"action": "dropped"}))
	ms.add(t, "rabbitmq_queue_messages_ready", 9, node(model.Labels{"vhost": "/", "queue": "orders"}))

	w := loadTestWorld(ms, map[string]model.Listen{"rone-3iha-server-0": {IP: "10.0.0.1", Port: "15692"}})

	assert.Equal(t, []string{"p:ns:StatefulSet:rone-3iha-server"}, applicationIds(w))
	app := w.GetApplication(model.NewApplicationId("p", "ns", model.ApplicationKindStatefulSet, "rone-3iha-server"))
	require.Len(t, app.Instances, 2)
	assert.Equal(t, model.ApplicationTypeRabbitmq, app.ApplicationType())
	assert.Equal(t, model.AuditReportRabbitmq, app.ApplicationType().AuditReport())
	r := app.GetInstance("rone-3iha-server-0", "").Rabbitmq
	assert.True(t, r.BlocksPublishers())
	assert.Equal(t, float32(2), r.Unroutable["dropped"].Last())
	assert.Equal(t, float32(9), r.QueueReady[model.RabbitmqQueue{Vhost: "/", Queue: "orders"}].Last())
}
