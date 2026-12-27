package httpserver

import (
 "context"
 "net/http"
 "sort"
 "time"

 "github.com/shejby/hex/internal/readiness"
 "github.com/shejby/hex/internal/storage"
)

type RecoveryReader interface { GetRecoveryData(context.Context,string,int)(storage.RecoveryData,error) }
type recoveryResponse struct {
 readiness.Result
 LatestSleepHours *float64 `json:"latest_sleep_hours,omitempty"`
 BaselineSleepHours *float64 `json:"baseline_sleep_hours,omitempty"`
 LatestHRV *float64 `json:"latest_hrv,omitempty"`
 BaselineHRV *float64 `json:"baseline_hrv,omitempty"`
 LatestRestingHR *float64 `json:"latest_resting_heart_rate,omitempty"`
 BaselineRestingHR *float64 `json:"baseline_resting_heart_rate,omitempty"`
 LoadRatio *float64 `json:"training_load_ratio,omitempty"`
 UpdatedAt string `json:"updated_at,omitempty"`
}
func recoveryReadiness(reader Reader,profiles ProfileStore)http.HandlerFunc{
 return func(w http.ResponseWriter,r *http.Request){
  dataStore,ok:=reader.(RecoveryReader);if reader==nil||!ok||profiles==nil{writeError(w,http.StatusServiceUnavailable,"recovery data is unavailable");return}
  profile,err:=profiles.GetProfile(r.Context());if err!=nil{writeReadError(w,err);return}
  data,err:=dataStore.GetRecoveryData(r.Context(),"",365);if err!=nil{writeReadError(w,err);return}
  now:=time.Now().UTC();type dayValue struct{sum float64;n int}
  sleepByDay:=map[string]float64{};for _,s:=range data.Sleep{t,e:=time.Parse(time.RFC3339Nano,s.SessionStart);if e==nil&&s.TotalSleepSeconds>0{sleepByDay[t.UTC().Format("2006-01-02")]=s.TotalSleepSeconds/3600}}
  metricDays:=map[string]map[string]dayValue{}
  for _,m:=range data.Metrics{t,e:=time.Parse(time.RFC3339Nano,m.Timestamp);if e!=nil{continue};day:=t.UTC().Format("2006-01-02");if metricDays[m.Name]==nil{metricDays[m.Name]=map[string]dayValue{}};v:=metricDays[m.Name][day];v.sum+=m.Value;v.n++;metricDays[m.Name][day]=v}
  dates:=make([]string,0,len(sleepByDay));for d:=range sleepByDay{dates=append(dates,d)};for name,days:=range metricDays{_ = name;for d:=range days{dates=append(dates,d)}}
  if len(dates)==0{writeJSON(w,http.StatusOK,recoveryResponse{Result:readiness.Calculate(readiness.Input{})});return}
  sort.Strings(dates);latestDay:=dates[len(dates)-1];latestDate,_:=time.Parse("2006-01-02",latestDay);baselineStart:=latestDate.AddDate(0,0,-28)
  avg:=func(values map[string]float64)(*float64,*float64){var current *float64;var sum float64;var n int;for day,v:=range values{d,e:=time.Parse("2006-01-02",day);if e!=nil{continue};if day==latestDay{x:=v;current=&x}else if !d.Before(baselineStart)&&d.Before(latestDate){sum+=v;n++}};var base *float64;if n>0{x:=sum/float64(n);base=&x};return current,base}
  sleepNow,sleepBase:=avg(sleepByDay)
  metricAvg:=func(name string)(*float64,*float64){values:=map[string]float64{};for d,v:=range metricDays[name]{if v.n>0{values[d]=v.sum/float64(v.n)}};return avg(values)}
  hrvNow,hrvBase:=metricAvg("Heart Rate Variability");rhrNow,rhrBase:=metricAvg("Resting Heart Rate")
  loadRatio:=0.0
  workouts,_,listErr:=reader.ListWorkouts(r.Context(),100,0,baselineStart.Format(time.RFC3339),"")
  if listErr==nil{var recent,prior float64;for _,v:=range workouts{if !isRunning(v.Type){continue};d,e:=time.Parse(time.RFC3339Nano,v.StartDate);if e!=nil{continue};km:=distanceKM(v.Distance,v.DistanceUnit);if !d.Before(latestDate.AddDate(0,0,-7)){recent+=km}else if !d.Before(baselineStart){prior+=km}};if prior>0{loadRatio=recent/(prior/4)}}
  input:=readiness.Input{LoadRatio:loadRatio}
  if sleepNow!=nil{input.SleepHours=*sleepNow};if sleepBase!=nil{input.BaselineSleepHours=*sleepBase}
  if hrvNow!=nil{input.HRV=*hrvNow};if hrvBase!=nil{input.BaselineHRV=*hrvBase}
  if rhrNow!=nil{input.RestingHR=*rhrNow};if rhrBase!=nil{input.BaselineRestingHR=*rhrBase}
  response:=recoveryResponse{Result:readiness.Calculate(input),LatestSleepHours:sleepNow,BaselineSleepHours:sleepBase,LatestHRV:hrvNow,BaselineHRV:hrvBase,LatestRestingHR:rhrNow,BaselineRestingHR:rhrBase}
  if loadRatio>0{response.LoadRatio=&loadRatio};if latestDay!=""{response.UpdatedAt=latestDay}
  _=profile
  writeJSON(w,http.StatusOK,response)
 }
}
