package auditor

import (
	"testing"

	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func addGaleraNode(a *appAuditor, ctx timeseries.Context, name, role, state string) *model.Instance {
	i := model.NewInstance(name, a.app)
	i.Pod = &model.Pod{Phase: "Running", Ready: constSeries(ctx, 1)}
	i.UpdateClusterRole(role, constSeries(ctx, 1))
	i.Mysql = model.NewMysql()
	i.Mysql.Up = constSeries(ctx, 1)
	g := i.Mysql.GetOrCreateGalera()
	g.Ready = constSeries(ctx, 1)
	g.ClusterSize = constSeries(ctx, 3)
	g.ClusterStatus.Update(constSeries(ctx, 1), "primary")
	g.LocalState.Update(constSeries(ctx, 1), state)
	a.app.Instances = append(a.app.Instances, i)
	return i
}

// auditMysql returns the report and its table as "role | status | replication" by instance.
func auditMysql(t *testing.T, a *appAuditor) (*model.AuditReport, map[string]string) {
	a.reports = nil
	a.mysql()
	require.Len(t, a.reports, 1)
	rows := map[string]string{}
	for _, r := range a.reports[0].GetOrCreateTable("Instance", "Role", "Status", "Queries", "Latency", "Replication status", "Replication lag", "DB Size", "Version").Rows {
		require.Len(t, r.Cells, 9)
		rows[r.Cells[0].Value] = r.Cells[1].Value + " | " + r.Cells[2].Value + " | " + r.Cells[5].Value
	}
	return a.reports[0], rows
}

func TestMysqlGaleraReport(t *testing.T) {
	a, ctx := dbTestAuditor("shop")
	addGaleraNode(a, ctx, "shop-0", "primary", "synced")
	donor := addGaleraNode(a, ctx, "shop-1", "replica", "synced")
	addGaleraNode(a, ctx, "shop-2", "replica", "synced")

	r, rows := auditMysql(t, a)
	assert.Empty(t, failing(r))
	assert.Equal(t, map[string]string{
		"shop-0": "primary | up | synced (3 nodes)",
		"shop-1": "replica | up | synced (3 nodes)",
		"shop-2": "replica | up | synced (3 nodes)",
	}, rows)

	donor.Mysql.Galera.LocalState = model.LabelLastValue{}
	donor.Mysql.Galera.LocalState.Update(constSeries(ctx, 1), "donor/desynced")
	r, rows = auditMysql(t, a)
	assert.Equal(t, []string{"Mysql replication status"}, failing(r))
	assert.Equal(t, "replica | up | donor/desynced", rows["shop-1"])

	donor.Mysql.Galera.ClusterStatus = model.LabelLastValue{}
	donor.Mysql.Galera.ClusterStatus.Update(constSeries(ctx, 1), "non-primary")
	donor.Mysql.Galera.Ready = constSeries(ctx, 0)
	r, rows = auditMysql(t, a)
	assert.ElementsMatch(t, []string{"Mysql availability", "Mysql replication status"}, failing(r))
	assert.Equal(t, "replica | refuses queries (wsrep_ready is OFF) | cut off from the cluster", rows["shop-1"])
}

func TestMysqlReportShowsAPodNotScrapedYet(t *testing.T) {
	a, ctx := dbTestAuditor("shop")
	addGaleraNode(a, ctx, "shop-0", "primary", "synced")
	replaced := model.NewInstance("shop-1", a.app)
	replaced.Pod = &model.Pod{Phase: "Running", Ready: constSeries(ctx, 0)}
	a.app.Instances = append(a.app.Instances, replaced)

	r, rows := auditMysql(t, a)
	assert.Equal(t, []string{"Mysql availability"}, failing(r))
	assert.Equal(t, " | down (the pod is not ready) | ", rows["shop-1"])

	// Ready, but the agent has not found it yet: nothing to report.
	replaced.Pod.Ready = constSeries(ctx, 1)
	r, rows = auditMysql(t, a)
	assert.Empty(t, failing(r))
	assert.NotContains(t, rows, "shop-1")

	// The old pod of the same name is gone, not down.
	replaced.Pod = &model.Pod{}
	r, _ = auditMysql(t, a)
	assert.Empty(t, failing(r))
}
