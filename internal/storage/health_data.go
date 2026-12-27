package storage

import (
 "context"
 "database/sql"
 "fmt"
 "github.com/shejby/hex/internal/healthimport"
)

type SleepRecord struct {
 SessionStart string `json:"session_start"`
 SessionEnd string `json:"session_end"`
 TotalSleepSeconds float64 `json:"total_sleep_seconds"`
 AwakeSeconds float64 `json:"awake_seconds"`
 CoreSeconds float64 `json:"core_seconds"`
 DeepSeconds float64 `json:"deep_seconds"`
 REMSeconds float64 `json:"rem_seconds"`
 AsleepUnspecifiedSeconds float64 `json:"asleep_unspecified_seconds"`
}
type RecoveryMetricRecord struct {
 Name string `json:"name"`
 Timestamp string `json:"timestamp"`
 Value float64 `json:"value"`
 Unit string `json:"unit"`
}
type RecoveryData struct {
 Sleep []SleepRecord `json:"sleep"`
 Metrics []RecoveryMetricRecord `json:"metrics"`
}
func saveSleep(ctx context.Context,tx *sql.Tx,p int64,v healthimport.SleepSummary)error{
 _,e:=tx.ExecContext(ctx,`INSERT INTO sleep_sessions(profile_id,session_start,session_end,total_sleep_seconds,awake_seconds,core_seconds,deep_seconds,rem_seconds,asleep_unspecified_seconds) VALUES(?,?,?,?,?,?,?,?,?)
 ON CONFLICT(profile_id,session_start,session_end) DO UPDATE SET total_sleep_seconds=excluded.total_sleep_seconds,awake_seconds=excluded.awake_seconds,core_seconds=excluded.core_seconds,deep_seconds=excluded.deep_seconds,rem_seconds=excluded.rem_seconds,asleep_unspecified_seconds=excluded.asleep_unspecified_seconds`,p,v.SessionStart,v.SessionEnd,v.TotalSleepSeconds,v.AwakeSeconds,v.CoreSeconds,v.DeepSeconds,v.REMSeconds,v.AsleepUnspecifiedSeconds)
 if e!=nil{return fmt.Errorf("store sleep session: %w",e)};return nil
}
func saveMetric(ctx context.Context,tx *sql.Tx,p int64,v healthimport.HealthMetric)error{
 if v.Name!="Heart Rate Variability"&&v.Name!="Resting Heart Rate"{return nil};if v.Value<=0{return nil};if (v.Name=="Heart Rate Variability"&&v.Unit!="ms")||(v.Name=="Resting Heart Rate"&&v.Unit!="bpm"){return nil}
 _,e:=tx.ExecContext(ctx,`INSERT INTO recovery_metrics(profile_id,metric_name,timestamp,value,unit) VALUES(?,?,?,?,?) ON CONFLICT(profile_id,metric_name,timestamp,unit) DO UPDATE SET value=excluded.value`,p,v.Name,v.Timestamp,v.Value,v.Unit)
 if e!=nil{return fmt.Errorf("store recovery metric: %w",e)};return nil
}
func (s *Store) saveHealthData(ctx context.Context,tx *sql.Tx,p int64,doc healthimport.Document)error{
 for _,v:=range doc.SleepSummaries{if e:=saveSleep(ctx,tx,p,v);e!=nil{return e}}
 for _,v:=range doc.HealthMetrics{if e:=saveMetric(ctx,tx,p,v);e!=nil{return e}}
 return nil
}
func (s *Store) GetRecoveryData(ctx context.Context,profileID int64,from string,limit int)(RecoveryData,error){
 if limit<1||limit>1000{limit=365};out:=RecoveryData{Sleep:[]SleepRecord{},Metrics:[]RecoveryMetricRecord{}}
 rows,e:=s.db.QueryContext(ctx,`SELECT session_start,session_end,total_sleep_seconds,awake_seconds,core_seconds,deep_seconds,rem_seconds,asleep_unspecified_seconds FROM sleep_sessions WHERE profile_id=? AND (?='' OR session_start>=?) ORDER BY session_start DESC LIMIT ?`,profileID,from,from,limit);if e!=nil{return out,e}
 for rows.Next(){var v SleepRecord;if e=rows.Scan(&v.SessionStart,&v.SessionEnd,&v.TotalSleepSeconds,&v.AwakeSeconds,&v.CoreSeconds,&v.DeepSeconds,&v.REMSeconds,&v.AsleepUnspecifiedSeconds);e!=nil{rows.Close();return out,e};out.Sleep=append(out.Sleep,v)}
 if e=rows.Err();e!=nil{rows.Close();return out,e};rows.Close()
 rows,e=s.db.QueryContext(ctx,`SELECT metric_name,timestamp,value,unit FROM recovery_metrics WHERE profile_id=? AND (?='' OR timestamp>=?) ORDER BY timestamp DESC LIMIT ?`,profileID,from,from,limit*2);if e!=nil{return out,e};defer rows.Close()
 for rows.Next(){var v RecoveryMetricRecord;if e=rows.Scan(&v.Name,&v.Timestamp,&v.Value,&v.Unit);e!=nil{return out,e};out.Metrics=append(out.Metrics,v)}
 return out,rows.Err()
}
