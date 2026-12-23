package auditor

import (
	"encoding/json"
	"testing"

	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func addKafkaBroker(a *appAuditor, ctx timeseries.Context, name string) *model.Kafka {
	i := model.NewInstance(name, a.app)
	i.Kafka = model.NewKafka()
	i.Kafka.Up = constSeries(ctx, 1)
	a.app.Instances = append(a.app.Instances, i)
	return i.Kafka
}

func addRabbitmqNode(a *appAuditor, ctx timeseries.Context, name string) *model.Rabbitmq {
	i := model.NewInstance(name, a.app)
	r := model.NewRabbitmq()
	r.Up = constSeries(ctx, 1)
	r.Alarms["memory"] = constSeries(ctx, 0)
	r.Alarms["disk"] = constSeries(ctx, 0)
	i.Rabbitmq = r
	a.app.Instances = append(a.app.Instances, i)
	return r
}

func auditKafka(t *testing.T, a *appAuditor) *model.AuditReport {
	a.reports = nil
	a.kafka()
	require.Len(t, a.reports, 1)
	assert.Equal(t, model.AuditReportKafka, a.reports[0].Name)
	return a.reports[0]
}

func auditRabbitmq(t *testing.T, a *appAuditor) *model.AuditReport {
	a.reports = nil
	a.rabbitmq()
	require.Len(t, a.reports, 1)
	assert.Equal(t, model.AuditReportRabbitmq, a.reports[0].Name)
	return a.reports[0]
}

// chartValues returns the last value of each series of a chart.
func chartValues(t *testing.T, ch *model.Chart) map[string]float32 {
	require.NotNil(t, ch)
	data, err := json.Marshal(ch.Series)
	require.NoError(t, err)
	var series []struct {
		Name string    `json:"name"`
		Data []float32 `json:"data"`
	}
	require.NoError(t, json.Unmarshal(data, &series))
	res := map[string]float32{}
	for _, s := range series {
		res[s.Name] = s.Data[len(s.Data)-1]
	}
	return res
}

func TestKafkaReport(t *testing.T) {
	a, ctx := dbTestAuditor("kafka")
	a.kafka()
	assert.Empty(t, a.reports, "no tab until a broker is scraped")

	var brokers []*model.Kafka
	for _, name := range []string{"kafka-0", "kafka-1", "kafka-2"} {
		k := addKafkaBroker(a, ctx, name)
		k.ClusterBrokers = constSeries(ctx, 3)
		k.TopicPartitions["orders"] = constSeries(ctx, 2)
		k.TopicUnderReplicated["orders"] = constSeries(ctx, 0)
		k.TopicSingleReplica["orders"] = constSeries(ctx, 0)
		k.TopicMessages["orders"] = constSeries(ctx, 10)
		k.LogDirTotal = constSeries(ctx, 100e9)
		k.LogDirUsable = constSeries(ctx, 75e9)
		brokers = append(brokers, k)
	}
	brokers[1].Controller = constSeries(ctx, 1)
	// The group has just moved from one coordinator to another: both report it.
	for _, k := range brokers[:2] {
		k.GroupLag[model.KafkaGroupTopic{Group: "billing", Topic: "orders"}] = constSeries(ctx, 5)
		k.GroupLag[model.KafkaGroupTopic{Group: "billing", Topic: "refunds"}] = constSeries(ctx, 2)
		k.GroupMembers["billing"] = constSeries(ctx, 4)
	}

	r := auditKafka(t, a)
	assert.Empty(t, failing(r))
	assert.Equal(t, map[string]float32{"orders": 30}, chartValues(t, r.GetOrCreateChart("Messages in by topic, per second", nil)), "each broker has its own partitions")
	assert.Equal(t, map[string]float32{"billing": 7}, chartValues(t, r.GetOrCreateChart("Consumer lag by group, messages", nil)), "one coordinator reports the whole group")
	assert.Equal(t, map[string]float32{"billing": 4}, chartValues(t, r.GetOrCreateChart("Consumer group members", nil)))
	assert.InDelta(t, 25, chartValues(t, r.GetOrCreateChart("Disk usage by broker, %", nil))["kafka-0"], 0.01)

	table := r.GetOrCreateTable("Broker", "Status", "Controller", "Partitions led", "Disk used", "Version")
	require.Len(t, table.Rows, 3)
	assert.Empty(t, table.Rows[0].Cells[2].Value)
	assert.Equal(t, "active", table.Rows[1].Cells[2].Value)
	assert.Equal(t, "2", table.Rows[0].Cells[3].Value)
	assert.Equal(t, "25% (25 GB / 100 GB)", table.Rows[0].Cells[4].Value)

	brokers[2].Up = constSeries(ctx, 0)
	assert.Equal(t, []string{"Kafka availability"}, failing(auditKafka(t, a)))

	brokers[0].TopicOffline["payments"] = constSeries(ctx, 1)
	brokers[0].TopicUnderReplicated["orders"] = constSeries(ctx, 2)
	brokers[1].TopicUnderReplicated["orders"] = constSeries(ctx, 1)
	r = auditKafka(t, a)
	assert.ElementsMatch(t,
		[]string{"Kafka availability", "Kafka offline partitions", "Kafka under-replicated partitions"},
		failing(r))
	for _, ch := range r.Checks {
		switch ch.Id {
		case model.Checks.KafkaOfflinePartitions.Id:
			assert.Equal(t, []string{"payments"}, ch.Details.Items(), "the finding names the topic")
		case model.Checks.KafkaUnderReplicated.Id:
			assert.Equal(t, 1, ch.Items().Len(), "one topic, however many brokers lead its partitions")
		}
	}
}

func TestKafkaSingleCopyTopics(t *testing.T) {
	a, ctx := dbTestAuditor("kafka")
	k := addKafkaBroker(a, ctx, "kafka-0")
	k.ClusterBrokers = constSeries(ctx, 1)
	k.TopicSingleReplica["orders"] = constSeries(ctx, 1)
	assert.Empty(t, failing(auditKafka(t, a)), "one broker cannot keep a second copy")

	k.ClusterBrokers = constSeries(ctx, 3)
	assert.Equal(t, []string{"Kafka topics with a single copy"}, failing(auditKafka(t, a)))

	// The other broker is down and gone from the metadata: the cluster still has two.
	k.ClusterBrokers = constSeries(ctx, 1)
	addKafkaBroker(a, ctx, "kafka-1").Up = constSeries(ctx, 0)
	assert.ElementsMatch(t, []string{"Kafka availability", "Kafka topics with a single copy"}, failing(auditKafka(t, a)))
}

func TestRabbitmqReport(t *testing.T) {
	a, ctx := dbTestAuditor("rabbitmq-server")
	a.rabbitmq()
	assert.Empty(t, a.reports, "no tab until a node is scraped")

	orders := model.RabbitmqQueue{Vhost: "/", Queue: "orders"}
	var nodes []*model.Rabbitmq
	for _, name := range []string{"rabbitmq-server-0", "rabbitmq-server-1", "rabbitmq-server-2"} {
		n := addRabbitmqNode(a, ctx, name)
		n.MemoryUsed = constSeries(ctx, 100e6)
		n.MemoryLimit = constSeries(ctx, 400e6)
		n.DiskFree = constSeries(ctx, 10e9)
		n.DiskFreeLimit = constSeries(ctx, 50e6)
		n.Published = constSeries(ctx, 3)
		n.Connections = constSeries(ctx, 2)
		nodes = append(nodes, n)
	}
	// The queue has just moved to another leader: both nodes report it.
	for _, n := range nodes[:2] {
		n.QueueReady[orders] = constSeries(ctx, 5000)
		n.QueueConsumers[orders] = constSeries(ctx, 1)
	}

	r := auditRabbitmq(t, a)
	assert.Empty(t, failing(r), "a backlog that is being consumed is not a warning")
	assert.Equal(t, map[string]float32{"orders": 5000}, chartValues(t, r.GetOrCreateChartInGroup("Messages <selector> by queue", "ready", nil)), "the leader reports the whole queue")
	assert.Equal(t, map[string]float32{"orders": 1}, chartValues(t, r.GetOrCreateChart("Consumers by queue", nil)))
	assert.Equal(t, map[string]float32{"published": 9}, chartValues(t, r.GetOrCreateChart("Messages, per second", nil)), "each node counts its own messages")

	table := r.GetOrCreateTable("Node", "Status", "Memory used", "Disk free / limit", "Connections", "Version")
	require.Len(t, table.Rows, 3)
	assert.Equal(t, "25% (100 MB / 400 MB)", table.Rows[0].Cells[2].Value)
	assert.Equal(t, "10 GB / 50 MB", table.Rows[0].Cells[3].Value)

	nodes[2].Up = constSeries(ctx, 0)
	assert.Equal(t, []string{"RabbitMQ availability"}, failing(auditRabbitmq(t, a)))
	nodes[2].Up = constSeries(ctx, 1)

	for _, alarm := range []string{"memory", "disk"} {
		nodes[1].Alarms[alarm] = constSeries(ctx, 1)
		assert.Equal(t, []string{"RabbitMQ memory and disk alarms"}, failing(auditRabbitmq(t, a)), alarm)
		nodes[1].Alarms[alarm] = constSeries(ctx, 0)
	}
	nodes[1].Alarms["file_descriptors"] = constSeries(ctx, 1)
	assert.Empty(t, failing(auditRabbitmq(t, a)), "running out of file descriptors does not block publishers")
}

func TestRabbitmqQueueConsumers(t *testing.T) {
	a, ctx := dbTestAuditor("rabbitmq-server")
	n := addRabbitmqNode(a, ctx, "rabbitmq-server-0")
	q := model.RabbitmqQueue{Vhost: "shop", Queue: "orders"}
	n.QueueConsumers[q] = constSeries(ctx, 0)

	n.QueueReady[q] = constSeries(ctx, 0)
	assert.Empty(t, failing(auditRabbitmq(t, a)), "an unused queue")

	n.QueueReady[q] = constSeries(ctx, 5000)
	r := auditRabbitmq(t, a)
	assert.Equal(t, []string{"RabbitMQ queues without consumers"}, failing(r))
	for _, ch := range r.Checks {
		if ch.Id == model.Checks.RabbitmqQueueConsumers.Id {
			assert.Equal(t, []string{"shop/orders"}, ch.Details.Items())
		}
	}

	delete(n.QueueConsumers, q)
	assert.Empty(t, failing(auditRabbitmq(t, a)), "the number of consumers is not known")
}
