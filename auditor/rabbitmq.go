package auditor

import (
	"fmt"

	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
	"github.com/coroot/coroot/utils"
	"github.com/dustin/go-humanize"
)

// The tab exists once the cluster agent scrapes at least one node.
func (a *appAuditor) rabbitmq() {
	if !a.app.IsRabbitmq() {
		return
	}

	report := a.addReport(model.AuditReportRabbitmq)

	availabilityCheck := report.CreateCheck(model.Checks.RabbitmqAvailability)
	alarmsCheck := report.CreateCheck(model.Checks.RabbitmqAlarms)
	consumersCheck := report.CreateCheck(model.Checks.RabbitmqQueueConsumers)

	table := report.GetOrCreateTable("Node", "Status", "Memory used", "Disk free / limit", "Connections", "Version")
	queuesChart := report.GetOrCreateChartGroup("Messages <selector> by queue", nil)
	ratesChart := report.GetOrCreateChart("Messages, per second", nil)
	problemsChart := report.GetOrCreateChart("Redelivered and unroutable messages, per second", nil)
	consumersChart := report.GetOrCreateChart("Consumers by queue", nil)
	connectionsChart := report.GetOrCreateChart("Connections and channels", nil)
	memoryChart := report.GetOrCreateChart("Memory by node, bytes", nil)

	availabilityCheck.AddWidget(table.Widget())
	alarmsCheck.AddWidget(memoryChart.Widget())
	consumersCheck.AddWidget(queuesChart.Widget())
	consumersCheck.AddWidget(consumersChart.Widget())

	// The leader reports the whole queue, see model.Rabbitmq.
	ready := newSeriesByName(timeseries.Max)
	unacked := newSeriesByName(timeseries.Max)
	consumers := newSeriesByName(timeseries.Max)
	totals := newSeriesByName(timeseries.NanSum)
	memoryLimit := timeseries.NewAggregate(timeseries.Min)

	for _, i := range a.app.Instances {
		r := i.Rabbitmq
		if r == nil {
			continue
		}
		obsolete := i.IsObsolete()

		if !obsolete && !r.IsUp() {
			availabilityCheck.AddItem("%s", i.Name)
		}

		if !obsolete && r.IsUp() {
			if r.BlocksPublishers() {
				alarmsCheck.AddItem("%s", i.Name)
			}
			for q, ts := range r.QueueReady {
				if ts.Last() > consumersCheck.Threshold && r.QueueConsumers[q].Last() == 0 {
					consumersCheck.AddItem("%s", q)
				}
			}
		}

		if !a.detailed {
			continue
		}

		if !obsolete {
			rabbitmqNodeRow(table, i)
		}

		for q, ts := range r.QueueReady {
			ready.add(q.String(), ts)
		}
		for q, ts := range r.QueueUnacked {
			unacked.add(q.String(), ts)
		}
		for q, ts := range r.QueueConsumers {
			consumers.add(q.String(), ts)
		}
		totals.add("published", r.Published)
		totals.add("delivered", r.Delivered)
		totals.add("acknowledged", r.Acknowledged)
		totals.add("redelivered", r.Redelivered)
		totals.add("unroutable, dropped", r.Unroutable["dropped"])
		totals.add("unroutable, returned to the publisher", r.Unroutable["returned"])
		totals.add("connections", r.Connections)
		totals.add("channels", r.Channels)
		memoryChart.AddSeries(i.Name, r.MemoryUsed)
		if !obsolete {
			memoryLimit.Add(r.MemoryLimit)
		}
	}

	nameItems(consumersCheck)

	if !a.detailed {
		return
	}

	queuesChart.GetOrCreateChart("ready").Feature().Stacked().Sorted().AddMany(ready.get(), 10, timeseries.Max)
	queuesChart.GetOrCreateChart("unacked").Stacked().Sorted().AddMany(unacked.get(), 10, timeseries.Max)
	consumersChart.Stacked().Sorted().AddMany(consumers.get(), 10, timeseries.Max)
	total := totals.get()
	for _, c := range []struct {
		chart *model.Chart
		names []string
	}{
		{ratesChart, []string{"published", "delivered", "acknowledged"}},
		{problemsChart, []string{"redelivered", "unroutable, dropped", "unroutable, returned to the publisher"}},
		{connectionsChart, []string{"connections", "channels"}},
	} {
		for _, name := range c.names {
			c.chart.AddSeries(name, total[name])
		}
	}
	memoryChart.SetThreshold("memory alarm", memoryLimit.Get())
}

func rabbitmqNodeRow(table *model.Table, i *model.Instance) {
	r := i.Rabbitmq
	status := model.NewTableCell().SetStatus(model.OK, "up")
	switch {
	case !r.IsUp():
		if v := r.Error.Value(); v != "" {
			status.SetStatus(model.WARNING, v)
		} else {
			status.SetStatus(model.WARNING, "down (no metrics)")
		}
	case r.BlocksPublishers():
		status.SetStatus(model.CRITICAL, "publishers are blocked")
	}
	if r.IsUp() {
		for _, alarm := range []string{"memory", "disk", "file_descriptors"} {
			if r.Alarms[alarm].Last() > 0 {
				status.AddTag("alarm: %s", alarm)
			}
		}
	}

	disk := model.NewTableCell()
	if free, limit := r.DiskFree.Last(), r.DiskFreeLimit.Last(); !timeseries.IsNaN(free) && !timeseries.IsNaN(limit) {
		disk.SetValue(fmt.Sprintf("%s / %s", humanize.Bytes(uint64(free)), humanize.Bytes(uint64(limit))))
	}

	table.AddRow(
		model.NewTableCell(i.Name),
		status,
		model.NewTableCell(formatUsage(r.MemoryUsed.Last(), r.MemoryLimit.Last())),
		disk,
		model.NewTableCell(utils.FormatFloat(r.Connections.Last())),
		model.NewTableCell(r.Version.Value()),
	)
}
