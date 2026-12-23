package auditor

import (
	"fmt"
	"strings"

	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
	"github.com/dustin/go-humanize"
)

// seriesByName joins what several instances report under one name (a topic, a
// queue): NanSum when each has its own share, Max when each reports the whole.
type seriesByName struct {
	f      timeseries.F
	byName map[string]*timeseries.Aggregate
}

func newSeriesByName(f timeseries.F) seriesByName {
	return seriesByName{f: f, byName: map[string]*timeseries.Aggregate{}}
}

func (s seriesByName) add(name string, ts *timeseries.TimeSeries) {
	agg := s.byName[name]
	if agg == nil {
		agg = timeseries.NewAggregate(s.f)
		s.byName[name] = agg
	}
	agg.Add(ts)
}

func (s seriesByName) get() map[string]model.SeriesData {
	res := make(map[string]model.SeriesData, len(s.byName))
	for name, agg := range s.byName {
		res[name] = agg.Get()
	}
	return res
}

// maxNamesInDetail keeps the finding readable when every topic is affected.
const maxNamesInDetail = 10

// nameItems says which topics or queues a check is about: its message has only
// their number.
func nameItems(check *model.Check) {
	names := check.Items().Items()
	if len(names) == 0 {
		return
	}
	more := ""
	if n := len(names) - maxNamesInDetail; n > 0 {
		names = names[:maxNamesInDetail]
		more = fmt.Sprintf(" and %d more", n)
	}
	check.AddDetail("%s%s", strings.Join(names, ", "), more)
}

// formatUsage is empty when either value is not known.
func formatUsage(used, total float32) string {
	if used >= 0 && total > 0 {
		return fmt.Sprintf("%.0f%% (%s / %s)", used/total*100, humanize.Bytes(uint64(used)), humanize.Bytes(uint64(total)))
	}
	return ""
}

type nodeConsumers struct {
	cpu    map[string]model.SeriesData
	memory map[string]model.SeriesData
}

const otherConsumers = "other"

func getNodeConsumers(node *model.Node, visible func(*model.Application) bool) *nodeConsumers {
	nc := &nodeConsumers{
		cpu:    map[string]model.SeriesData{},
		memory: map[string]model.SeriesData{},
	}
	for _, i := range node.Instances {
		for _, c := range i.Containers {
			app := i.Owner.Id.Name
			if visible != nil && !visible(i.Owner) {
				app = otherConsumers
			}
			if nc.cpu[app] == nil {
				nc.cpu[app] = timeseries.NewAggregate(timeseries.NanSum)
			}
			if nc.memory[app] == nil {
				nc.memory[app] = timeseries.NewAggregate(timeseries.NanSum)
			}
			nc.cpu[app].(*timeseries.Aggregate).Add(c.CpuUsage)
			nc.memory[app].(*timeseries.Aggregate).Add(c.MemoryRss)
		}
	}
	return nc
}

type nodeConsumersByNode struct {
	visible func(*model.Application) bool
	byNode  map[string]*nodeConsumers
}

func (m nodeConsumersByNode) get(node *model.Node) *nodeConsumers {
	name := node.GetName()
	ncs := m.byNode[name]
	if ncs == nil {
		ncs = getNodeConsumers(node, m.visible)
		m.byNode[name] = ncs
	}
	return ncs
}

func cpuByModeChart(ch *model.Chart, modes map[string]*timeseries.TimeSeries) {
	ch.Sorted()
	ch.Stacked()
	for _, mode := range []string{"user", "nice", "system", "wait", "iowait", "steal", "irq", "softirq"} {
		v, ok := modes[mode]
		if !ok {
			continue
		}
		var color string
		switch mode {
		case "user":
			color = "blue"
		case "system":
			color = "red"
		case "wait", "iowait":
			color = "orange"
		case "steal":
			color = "black"
		case "irq":
			color = "grey"
		case "softirq":
			color = "yellow"
		case "nice":
			color = "lightGreen"
		}
		ch.AddSeries(mode, v, color)
	}
}
