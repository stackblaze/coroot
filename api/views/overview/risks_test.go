package overview

import (
	"testing"

	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
	"github.com/stretchr/testify/assert"
)

func TestUnreplicatedQueues(t *testing.T) {
	up := timeseries.NewWithData(0, 15, []float32{1, 1})
	risks := func(set func(i *model.Instance), instances ...string) []string {
		w := model.NewWorld(0, 15, 15, 15)
		app := w.GetOrCreateApplication(model.NewApplicationId("", "ns", model.ApplicationKindDatabaseCluster, "q"), false)
		for _, name := range instances {
			i := app.GetOrCreateInstance(name, nil)
			i.GetOrCreateContainer(name, "server").MemoryRss = up
			set(i)
		}
		var res []string
		for _, r := range availabilityRisks(w) {
			res = append(res, r.Availability.Description)
		}
		return res
	}
	kafka := func(i *model.Instance) { i.Kafka = model.NewKafka() }
	rabbitmq := func(i *model.Instance) { i.Rabbitmq = model.NewRabbitmq() }

	assert.Equal(t, []string{"Kafka isn’t replicated - data loss possible"}, risks(kafka, "q-0"))
	assert.Empty(t, risks(kafka, "q-0", "q-1", "q-2"))
	assert.Equal(t, []string{"Rabbitmq isn’t replicated - data loss possible"}, risks(rabbitmq, "q-0"))
	assert.Empty(t, risks(rabbitmq, "q-0", "q-1", "q-2"))
}
