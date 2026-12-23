package model

import (
	"fmt"

	"github.com/coroot/coroot/timeseries"
)

type MysqlQueryKey struct {
	Schema string
	Query  string
}

func (k MysqlQueryKey) String() string {
	if k.Schema == "" {
		return k.Query
	}
	return fmt.Sprintf("%s: %s", k.Schema, k.Query)
}

type MysqlQueryStat struct {
	Calls     *timeseries.TimeSeries
	TotalTime *timeseries.TimeSeries
	LockTime  *timeseries.TimeSeries
}

type MysqlReplicationStatus struct {
	LastError LabelLastValue
	LastState LabelLastValue
	Status    *timeseries.TimeSeries
}

// MysqlGalera is what a Galera node says about itself and its cluster.
type MysqlGalera struct {
	Ready         *timeseries.TimeSeries
	ClusterSize   *timeseries.TimeSeries
	ClusterStatus LabelLastValue
	LocalState    LabelLastValue
}

// InPrimaryComponent is false on a node that is cut off from the majority.
func (g *MysqlGalera) InPrimaryComponent() bool {
	return g.ClusterStatus.Value() == "primary"
}

func (g *MysqlGalera) IsSynced() bool {
	return g.InPrimaryComponent() && g.LocalState.Value() == "synced"
}

// RefusesQueries is true while the node answers every query with an error.
func (g *MysqlGalera) RefusesQueries() bool {
	return g.Ready.Last() == 0
}

type MysqlTableIOStats struct {
	ReadTimePerSecond  *timeseries.TimeSeries
	WriteTimePerSecond *timeseries.TimeSeries
}

type Mysql struct {
	Up         *timeseries.TimeSeries
	ServerUUID LabelLastValue
	Error      LabelLastValue
	Warning    LabelLastValue
	Version    LabelLastValue
	PerQuery   map[MysqlQueryKey]*MysqlQueryStat

	LockedQueries                  map[MysqlQueryKey]*timeseries.TimeSeries
	AwaitingQueriesByBlockingQuery map[MysqlQueryKey]*timeseries.TimeSeries

	ReplicationSourceUUID LabelLastValue
	ReplicationIOStatus   *MysqlReplicationStatus
	ReplicationSQLStatus  *MysqlReplicationStatus
	ReplicationLagSeconds *timeseries.TimeSeries

	Galera *MysqlGalera // nil when the server is not a Galera node

	ConnectionsMax     *timeseries.TimeSeries
	ConnectionsCurrent *timeseries.TimeSeries
	ConnectionsNew     *timeseries.TimeSeries
	ConnectionsAborted *timeseries.TimeSeries

	BytesSent     *timeseries.TimeSeries
	BytesReceived *timeseries.TimeSeries

	Queries     *timeseries.TimeSeries
	SlowQueries *timeseries.TimeSeries

	TablesIOTime map[DbTableKey]*MysqlTableIOStats

	DatabaseSize map[string]*timeseries.TimeSeries
	TableSize    map[DbTableKey]*timeseries.TimeSeries
}

func NewMysql() *Mysql {
	return &Mysql{
		PerQuery:                       map[MysqlQueryKey]*MysqlQueryStat{},
		LockedQueries:                  map[MysqlQueryKey]*timeseries.TimeSeries{},
		AwaitingQueriesByBlockingQuery: map[MysqlQueryKey]*timeseries.TimeSeries{},
		TablesIOTime:                   map[DbTableKey]*MysqlTableIOStats{},
		DatabaseSize:                   map[string]*timeseries.TimeSeries{},
		TableSize:                      map[DbTableKey]*timeseries.TimeSeries{},
	}
}

func (r *Mysql) GetOrCreateGalera() *MysqlGalera {
	if r.Galera == nil {
		r.Galera = &MysqlGalera{}
	}
	return r.Galera
}

func (r *Mysql) IsUp() bool {
	return r.Up.Last() > 0
}
