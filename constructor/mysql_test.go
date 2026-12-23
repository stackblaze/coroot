package constructor

import (
	"testing"

	"github.com/coroot/coroot/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMariadbGaleraRolesAndState(t *testing.T) {
	ms := loadedMetrics{}
	labels := func(role string) model.Labels {
		return model.Labels{
			"label_app_kubernetes_io_name":     "mariadb",
			"label_app_kubernetes_io_instance": "shop",
			"label_k8s_mariadb_com_role":       role,
		}
	}
	ms.addPod(t, "shop-0", "10.0.0.1", "StatefulSet", "shop", labels("replica"))
	ms.addPod(t, "shop-1", "10.0.0.2", "StatefulSet", "shop", labels("primary"))
	ms.add(t, "mysql_up", 1, model.Labels{"address": "10.0.0.1:3306"})
	ms.add(t, "mysql_up", 1, model.Labels{"address": "10.0.0.2:3306"})
	ms.add(t, "mysql_wsrep_ready", 1, model.Labels{"address": "10.0.0.1:3306"})
	ms.add(t, "mysql_wsrep_cluster_size", 2, model.Labels{"address": "10.0.0.1:3306"})
	ms.add(t, "mysql_wsrep_cluster_status", 1, model.Labels{"address": "10.0.0.1:3306", "status": "primary"})
	ms.add(t, "mysql_wsrep_local_state", 1, model.Labels{"address": "10.0.0.1:3306", "state": "synced"})

	w := loadTestWorld(ms, map[string]model.Listen{
		"shop-0": {IP: "10.0.0.1", Port: "3306"},
		"shop-1": {IP: "10.0.0.2", Port: "3306"},
	})

	assert.Equal(t, []string{"p:ns:StatefulSet:shop"}, applicationIds(w))
	app := w.GetApplication(model.NewApplicationId("p", "ns", model.ApplicationKindStatefulSet, "shop"))
	require.Len(t, app.Instances, 2)
	node0, node1 := app.GetInstance("shop-0", ""), app.GetInstance("shop-1", "")
	assert.Equal(t, model.ClusterRoleReplica, node0.ClusterRoleLast())
	assert.Equal(t, model.ClusterRolePrimary, node1.ClusterRoleLast())
	assert.True(t, node0.Mysql.Galera.IsSynced())
	assert.False(t, node0.Mysql.Galera.RefusesQueries())
	assert.Equal(t, float32(2), node0.Mysql.Galera.ClusterSize.Last())
	assert.Nil(t, node1.Mysql.Galera, "a server without wsrep metrics is not a Galera node")
}
