package constructor

import (
	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
)

func rabbitmq(instance *model.Instance, queryName string, m *model.MetricValues) {
	if instance == nil {
		return
	}
	if instance.Rabbitmq == nil {
		instance.Rabbitmq = model.NewRabbitmq()
	}
	r := instance.Rabbitmq
	switch queryName {
	case "rabbitmq_up":
		r.Up = merge(r.Up, m.Values, timeseries.Any)
	case "rabbitmq_scrape_error":
		r.Error.Update(m.Values, m.Labels["error"])
	case "rabbitmq_info":
		r.Cluster.Update(m.Values, m.Labels["cluster"])
		r.Node.Update(m.Values, m.Labels["node"])
		r.Version.Update(m.Values, m.Labels["version"])
	case "rabbitmq_cluster_nodes_seen":
		r.ClusterNodesSeen = merge(r.ClusterNodesSeen, m.Values, timeseries.Any)
	case "rabbitmq_node_memory_used_bytes":
		r.MemoryUsed = merge(r.MemoryUsed, m.Values, timeseries.Any)
	case "rabbitmq_node_memory_limit_bytes":
		r.MemoryLimit = merge(r.MemoryLimit, m.Values, timeseries.Any)
	case "rabbitmq_node_disk_free_bytes":
		r.DiskFree = merge(r.DiskFree, m.Values, timeseries.Any)
	case "rabbitmq_node_disk_free_limit_bytes":
		r.DiskFreeLimit = merge(r.DiskFreeLimit, m.Values, timeseries.Any)
	case "rabbitmq_node_alarm":
		a := m.Labels["alarm"]
		r.Alarms[a] = merge(r.Alarms[a], m.Values, timeseries.Any)
	case "rabbitmq_node_connections":
		r.Connections = merge(r.Connections, m.Values, timeseries.Any)
	case "rabbitmq_node_channels":
		r.Channels = merge(r.Channels, m.Values, timeseries.Any)
	case "rabbitmq_messages_published_total":
		r.Published = merge(r.Published, m.Values, timeseries.Any)
	case "rabbitmq_messages_delivered_total":
		r.Delivered = merge(r.Delivered, m.Values, timeseries.Any)
	case "rabbitmq_messages_acknowledged_total":
		r.Acknowledged = merge(r.Acknowledged, m.Values, timeseries.Any)
	case "rabbitmq_messages_redelivered_total":
		r.Redelivered = merge(r.Redelivered, m.Values, timeseries.Any)
	case "rabbitmq_messages_unroutable_total":
		a := m.Labels["action"]
		r.Unroutable[a] = merge(r.Unroutable[a], m.Values, timeseries.Any)
	case "rabbitmq_queue_messages_ready":
		q := model.RabbitmqQueue{Vhost: m.Labels["vhost"], Queue: m.Labels["queue"]}
		r.QueueReady[q] = merge(r.QueueReady[q], m.Values, timeseries.Any)
	case "rabbitmq_queue_messages_unacked":
		q := model.RabbitmqQueue{Vhost: m.Labels["vhost"], Queue: m.Labels["queue"]}
		r.QueueUnacked[q] = merge(r.QueueUnacked[q], m.Values, timeseries.Any)
	case "rabbitmq_queue_consumers":
		q := model.RabbitmqQueue{Vhost: m.Labels["vhost"], Queue: m.Labels["queue"]}
		r.QueueConsumers[q] = merge(r.QueueConsumers[q], m.Values, timeseries.Any)
	}
}
