package model

import (
	"github.com/coroot/coroot/timeseries"
)

type RabbitmqQueue struct {
	Vhost string
	Queue string
}

// String leaves out the default virtual host, the only one most servers have.
func (q RabbitmqQueue) String() string {
	if q.Vhost == "/" {
		return q.Queue
	}
	return q.Vhost + "/" + q.Queue
}

// Rabbitmq holds the statistics the cluster agent reads from a RabbitMQ node.
// The node and message values are the node's own and add up over the nodes. A
// queue is reported by the node that leads it, and for a moment by two when the
// leader changes, so the queue values must not be added up.
type Rabbitmq struct {
	Up    *timeseries.TimeSeries
	Error LabelLastValue

	Cluster LabelLastValue
	Node    LabelLastValue
	Version LabelLastValue

	ClusterNodesSeen *timeseries.TimeSeries

	MemoryUsed    *timeseries.TimeSeries
	MemoryLimit   *timeseries.TimeSeries
	DiskFree      *timeseries.TimeSeries
	DiskFreeLimit *timeseries.TimeSeries
	Alarms        map[string]*timeseries.TimeSeries // by resource: memory, disk, file_descriptors

	Connections *timeseries.TimeSeries
	Channels    *timeseries.TimeSeries

	// Messages per second.
	Published    *timeseries.TimeSeries
	Delivered    *timeseries.TimeSeries
	Acknowledged *timeseries.TimeSeries
	Redelivered  *timeseries.TimeSeries
	Unroutable   map[string]*timeseries.TimeSeries // by action: dropped, returned

	QueueReady     map[RabbitmqQueue]*timeseries.TimeSeries
	QueueUnacked   map[RabbitmqQueue]*timeseries.TimeSeries
	QueueConsumers map[RabbitmqQueue]*timeseries.TimeSeries
}

func NewRabbitmq() *Rabbitmq {
	return &Rabbitmq{
		Alarms:         map[string]*timeseries.TimeSeries{},
		Unroutable:     map[string]*timeseries.TimeSeries{},
		QueueReady:     map[RabbitmqQueue]*timeseries.TimeSeries{},
		QueueUnacked:   map[RabbitmqQueue]*timeseries.TimeSeries{},
		QueueConsumers: map[RabbitmqQueue]*timeseries.TimeSeries{},
	}
}

func (r *Rabbitmq) IsUp() bool {
	return r.Up.Last() > 0
}

// BlocksPublishers: while a memory or disk alarm is raised on any node, the
// whole cluster stops reading from the connections that publish.
func (r *Rabbitmq) BlocksPublishers() bool {
	return r.Alarms["memory"].Last() > 0 || r.Alarms["disk"].Last() > 0
}
