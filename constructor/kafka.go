package constructor

import (
	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
)

func kafka(instance *model.Instance, queryName string, m *model.MetricValues) {
	if instance == nil {
		return
	}
	if instance.Kafka == nil {
		instance.Kafka = model.NewKafka()
	}
	k := instance.Kafka
	switch queryName {
	case "kafka_up":
		k.Up = merge(k.Up, m.Values, timeseries.Any)
	case "kafka_scrape_error":
		k.Error.Update(m.Values, m.Labels["error"])
	case "kafka_info":
		k.ClusterId.Update(m.Values, m.Labels["cluster_id"])
		k.BrokerId.Update(m.Values, m.Labels["broker_id"])
		k.Version.Update(m.Values, m.Labels["version"])
	case "kafka_cluster_brokers":
		k.ClusterBrokers = merge(k.ClusterBrokers, m.Values, timeseries.Any)
	case "kafka_controller":
		k.Controller = merge(k.Controller, m.Values, timeseries.Any)
	case "kafka_topic_partitions":
		t := m.Labels["topic"]
		k.TopicPartitions[t] = merge(k.TopicPartitions[t], m.Values, timeseries.Any)
	case "kafka_topic_under_replicated_partitions":
		t := m.Labels["topic"]
		k.TopicUnderReplicated[t] = merge(k.TopicUnderReplicated[t], m.Values, timeseries.Any)
	case "kafka_topic_single_replica_partitions":
		t := m.Labels["topic"]
		k.TopicSingleReplica[t] = merge(k.TopicSingleReplica[t], m.Values, timeseries.Any)
	case "kafka_topic_offline_partitions":
		t := m.Labels["topic"]
		k.TopicOffline[t] = merge(k.TopicOffline[t], m.Values, timeseries.Any)
	case "kafka_topic_messages_total":
		t := m.Labels["topic"]
		k.TopicMessages[t] = merge(k.TopicMessages[t], m.Values, timeseries.Any)
	case "kafka_topic_log_size_bytes":
		t := m.Labels["topic"]
		k.TopicLogSize[t] = merge(k.TopicLogSize[t], m.Values, timeseries.Any)
	case "kafka_log_dir_total_bytes":
		k.LogDirTotal = merge(k.LogDirTotal, m.Values, timeseries.Any)
	case "kafka_log_dir_usable_bytes":
		k.LogDirUsable = merge(k.LogDirUsable, m.Values, timeseries.Any)
	case "kafka_consumer_group_lag":
		gt := model.KafkaGroupTopic{Group: m.Labels["group"], Topic: m.Labels["topic"]}
		k.GroupLag[gt] = merge(k.GroupLag[gt], m.Values, timeseries.Any)
	case "kafka_consumer_group_members":
		// The state is a label, so a group that changes its state continues
		// in another series: the two are one line, not two groups.
		g := m.Labels["group"]
		k.GroupMembers[g] = merge(k.GroupMembers[g], m.Values, timeseries.Max)
	}
}
