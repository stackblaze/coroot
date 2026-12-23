package auditor

import (
	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
	"github.com/coroot/coroot/utils"
)

// The tab exists once the cluster agent scrapes at least one broker.
func (a *appAuditor) kafka() {
	if !a.app.IsKafka() {
		return
	}

	report := a.addReport(model.AuditReportKafka)

	availabilityCheck := report.CreateCheck(model.Checks.KafkaAvailability)
	offlineCheck := report.CreateCheck(model.Checks.KafkaOfflinePartitions)
	underReplicatedCheck := report.CreateCheck(model.Checks.KafkaUnderReplicated)
	singleCopyCheck := report.CreateCheck(model.Checks.KafkaSingleCopyTopics)

	table := report.GetOrCreateTable("Broker", "Status", "Controller", "Partitions led", "Disk used", "Version")
	messagesChart := report.GetOrCreateChart("Messages in by topic, per second", nil)
	lagChart := report.GetOrCreateChart("Consumer lag by group, messages", nil)
	underReplicatedChart := report.GetOrCreateChart("Under-replicated partitions by topic", nil)
	logSizeChart := report.GetOrCreateChart("Log size by topic (all copies), bytes", nil)
	diskChart := report.GetOrCreateChart("Disk usage by broker, %", nil)
	membersChart := report.GetOrCreateChart("Consumer group members", nil)

	availabilityCheck.AddWidget(table.Widget())
	underReplicatedCheck.AddWidget(underReplicatedChart.Widget())

	messages := newSeriesByName(timeseries.NanSum)
	underReplicated := newSeriesByName(timeseries.NanSum)
	logSize := newSeriesByName(timeseries.NanSum)
	// A group's coordinator reports the whole group, see model.Kafka.
	lag := newSeriesByName(timeseries.Max)
	members := newSeriesByName(timeseries.Max)

	severalBrokers := kafkaHasSeveralBrokers(a.app)

	for _, i := range a.app.Instances {
		k := i.Kafka
		if k == nil {
			continue
		}
		obsolete := i.IsObsolete()

		if !obsolete && !k.IsUp() {
			availabilityCheck.AddItem("%s", i.Name)
		}

		if !obsolete && k.IsUp() {
			addTopics(offlineCheck, k.TopicOffline)
			addTopics(underReplicatedCheck, k.TopicUnderReplicated)
			// A single broker cannot keep a second copy.
			if severalBrokers {
				addTopics(singleCopyCheck, k.TopicSingleReplica)
			}
		}

		if !a.detailed {
			continue
		}

		if !obsolete {
			kafkaBrokerRow(table, i)
		}

		for topic, ts := range k.TopicMessages {
			messages.add(topic, ts)
		}
		for topic, ts := range k.TopicUnderReplicated {
			// Only the affected topics are drawn: a chart of zero series says nothing.
			if ts.Reduce(timeseries.Max) > 0 {
				underReplicated.add(topic, ts)
			}
		}
		for topic, ts := range k.TopicLogSize {
			logSize.add(topic, ts)
		}
		lagOnBroker := newSeriesByName(timeseries.NanSum)
		for gt, ts := range k.GroupLag {
			lagOnBroker.add(gt.Group, ts)
		}
		for group, ts := range lagOnBroker.get() {
			lag.add(group, ts.Get())
		}
		for group, ts := range k.GroupMembers {
			members.add(group, ts)
		}
		diskChart.AddSeries(i.Name, timeseries.Aggregate2(k.LogDirTotal, k.LogDirUsable, func(total, usable float32) float32 { return (total - usable) / total * 100 }))
	}

	nameItems(offlineCheck)
	nameItems(underReplicatedCheck)
	nameItems(singleCopyCheck)

	if !a.detailed {
		return
	}

	messagesChart.Stacked().Sorted().AddMany(messages.get(), 10, timeseries.NanSum)
	lagChart.Sorted().AddMany(lag.get(), 10, timeseries.Max)
	underReplicatedChart.Stacked().Sorted().AddMany(underReplicated.get(), 10, timeseries.Max)
	logSizeChart.Stacked().Sorted().AddMany(logSize.get(), 10, timeseries.Max)
	membersChart.Sorted().AddMany(members.get(), 10, timeseries.Max)
}

// addTopics adds the topics that have at least one such partition.
func addTopics(check *model.Check, partitions map[string]*timeseries.TimeSeries) {
	for topic, ts := range partitions {
		if ts.Last() > 0 {
			check.AddItem("%s", topic)
		}
	}
}

// kafkaHasSeveralBrokers counts the brokers the cluster knows, and its pods:
// a broker that is down may be missing from what the others report.
func kafkaHasSeveralBrokers(app *model.Application) bool {
	pods := 0
	for _, i := range app.Instances {
		if i.Kafka == nil || i.IsObsolete() {
			continue
		}
		pods++
		if pods > 1 || i.Kafka.ClusterBrokers.Last() > 1 {
			return true
		}
	}
	return false
}

func kafkaBrokerRow(table *model.Table, i *model.Instance) {
	k := i.Kafka
	name := model.NewTableCell(i.Name)
	if id := k.BrokerId.Value(); id != "" {
		name.AddTag("id: %s", id)
	}

	status := model.NewTableCell().SetStatus(model.OK, "up")
	if !k.IsUp() {
		if v := k.Error.Value(); v != "" {
			status.SetStatus(model.WARNING, v)
		} else {
			status.SetStatus(model.WARNING, "down (no metrics)")
		}
	}

	controller := model.NewTableCell()
	if k.IsUp() && k.IsController() {
		controller.SetIcon("mdi-database-edit-outline", "rgba(0,0,0,0.87)").SetValue("active")
	}

	led := float32(0)
	for _, ts := range k.TopicPartitions {
		led = timeseries.NanSum(0, led, ts.Last())
	}
	partitions := model.NewTableCell()
	if k.IsUp() {
		partitions.SetValue(utils.FormatFloat(led))
	}

	total := k.LogDirTotal.Last()
	disk := model.NewTableCell(formatUsage(total-k.LogDirUsable.Last(), total))

	table.AddRow(name, status, controller, partitions, disk, model.NewTableCell(k.Version.Value()))
}
