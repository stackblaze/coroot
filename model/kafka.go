package model

import (
	"github.com/coroot/coroot/timeseries"
)

type KafkaGroupTopic struct {
	Group string
	Topic string
}

// Kafka holds the statistics the cluster agent reads from a Kafka broker.
// Partition values cover the partitions this broker leads, so they add up over
// the brokers. ClusterBrokers, TopicOffline and the consumer group values
// describe the whole cluster: one broker reports them at a time, and for a
// moment two do when that role moves, so they must not be added up.
type Kafka struct {
	Up    *timeseries.TimeSeries
	Error LabelLastValue

	ClusterId LabelLastValue
	BrokerId  LabelLastValue
	Version   LabelLastValue

	ClusterBrokers *timeseries.TimeSeries
	Controller     *timeseries.TimeSeries

	// By topic.
	TopicPartitions      map[string]*timeseries.TimeSeries
	TopicUnderReplicated map[string]*timeseries.TimeSeries
	TopicSingleReplica   map[string]*timeseries.TimeSeries
	TopicOffline         map[string]*timeseries.TimeSeries
	TopicMessages        map[string]*timeseries.TimeSeries // messages in, per second
	TopicLogSize         map[string]*timeseries.TimeSeries // on this broker's disk

	LogDirTotal  *timeseries.TimeSeries
	LogDirUsable *timeseries.TimeSeries

	GroupLag     map[KafkaGroupTopic]*timeseries.TimeSeries
	GroupMembers map[string]*timeseries.TimeSeries // by group
}

func NewKafka() *Kafka {
	return &Kafka{
		TopicPartitions:      map[string]*timeseries.TimeSeries{},
		TopicUnderReplicated: map[string]*timeseries.TimeSeries{},
		TopicSingleReplica:   map[string]*timeseries.TimeSeries{},
		TopicOffline:         map[string]*timeseries.TimeSeries{},
		TopicMessages:        map[string]*timeseries.TimeSeries{},
		TopicLogSize:         map[string]*timeseries.TimeSeries{},
		GroupLag:             map[KafkaGroupTopic]*timeseries.TimeSeries{},
		GroupMembers:         map[string]*timeseries.TimeSeries{},
	}
}

func (k *Kafka) IsUp() bool {
	return k.Up.Last() > 0
}

func (k *Kafka) IsController() bool {
	return k.Controller.Last() > 0
}
