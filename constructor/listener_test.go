package constructor

import (
	"testing"

	"github.com/coroot/coroot/model"
	"github.com/stretchr/testify/assert"
)

func TestListenerOf(t *testing.T) {
	l := model.Listen{IP: "10.0.0.7", Port: "9092"}
	instance := func(kind model.ApplicationKind, name string, active bool) *model.Instance {
		app := model.NewApplication(model.NewApplicationId("p", "ns", kind, name))
		i := app.GetOrCreateInstance(name, nil)
		i.TcpListens[l] = active
		return i
	}
	had := instance(model.ApplicationKindStatefulSet, "had-it", false)
	has := instance(model.ApplicationKindStatefulSet, "has-it", true)
	external := instance(model.ApplicationKindExternalService, "external", true)

	assert.Equal(t, has, listenerOf(l, nil, has))
	assert.Equal(t, has, listenerOf(l, had, has))
	assert.Equal(t, has, listenerOf(l, has, had))
	assert.Equal(t, had, listenerOf(l, external, had))
	assert.Equal(t, had, listenerOf(l, had, external))
}
