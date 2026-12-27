package httpserver

import (
 "context"
 "net/http"
 "sort"
 "time"

 "github.com/shejby/hex/internal/readiness"
 "github.com/shejby/hex/internal/storage"
)
type RecoveryReader interface { GetRecoveryData(context.Context,int64,string,int)(storage.RecoveryData,error) }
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
  store,ok:=reader.(RecoveryReader);if reader==nil||!ok||profiles==nil{writeError(w,http.StatusServiceUnavailable,"recovery data is unavailable");return}
  profile,err:=profiles.GetProfile(r.Context());if err!=nil{writeReadError(w,err);return};location,locErr:=time.LoadLocation(profile.Timezone);if locErr!=nil{location=time.UTC}
  data,err:=store.GetRecoveryData(r.Context(),profile.ID,"",365);if err!=nil{writeReadError(w,err);return}
  sleep:=map[string]float64{}
  for _,v:=range data.Sleep{t,e:=time.Parse(time.RFC3339Nano,v.SessionStart);if e==nil&&v.TotalSleepSeconds>0{sleep[t.In(location).Format("2006-01-02")]+=v.TotalSleepSeconds/3600}}
  metricDays:=map[string]map[string]float64{}
  metricCounts:=map[string]map[string]int{}
  for _,v:=range data.Metrics{t,e:=time.Parse(time.RFC3339Nano,v.Timestamp);if e!=nil{continue};day:=t.In(location).Format("2006-01-02");if metricDays[v.Name]==nil{metricDays[v.Name]=map[string]float64{};metricCounts[v.Name]=map[string]int{}};metricDays[v.Name][day]+=v.Value;metricCounts[v.Name][day]++}
  for name,days:=range metricDays{for day,total:=range days{days[day]=total/float64(metricCounts[name][day])}}
  allDays:=map[string]bool{}
  for d:=range sleep{allDays[d]=true};for _,days:=range metricDays{for d:=range days{allDays[d]=true}}
  dates:=make([]string,0,len(allDays));for d:=range allDays{dates=append(dates,d)};sort.Strings(dates)
  if len(dates)==0{writeJSON(w,http.StatusOK,recoveryResponse{Result:readiness.Calculate(readiness.Input{})});return}
  latestDay:=dates[len(dates)-1];latestDate,_:=time.ParseInLocation("2006-01-02",latestDay,location)
  average:=func(values map[string]float64)(*float64,*float64){
   if len(values)==0{return nil,nil};keys:=make([]string,0,len(values));for d:=range values{keys=append(keys,d)};sort.Strings(keys);currentDay:=keys[len(keys)-1];current:=values[currentDay]
   d,_:=time.ParseInLocation("2006-01-02",currentDay,location);start:=d.AddDate(0,0,-28);var sum float64;var count int
   for day,v:=range values{t,e:=time.ParseInLocation("2006-01-02",day,location);if e==nil&&!t.Before(start)&&t.Before(d){sum+=v;count++}}
   cur:=current;var base *float64;if count>=7{v:=sum/float64(count);base=&v};return &cur,base
  }
  sleepNow,sleepBase:=average(sleep)
  hrvNow,hrvBase:=average(metricDays["Heart Rate Variability"])
  rhrNow,rhrBase:=average(metricDays["Resting Heart Rate"])
  // Compare the latest seven days of running distance with the preceding 28-day average week.
  loadRatio:=0.0;from:=latestDate.AddDate(0,0,-28).Format(time.RFC3339);to:=latestDate.AddDate(0,0,1).Format(time.RFC3339)
  workouts,_,listErr:=reader.ListWorkouts(r.Context(),100,0,from,to)
  if listErr==nil{var recent,prior float64;for _,v:=range workouts{if !isRunning(v.Type){continue};d,e:=time.Parse(time.RFC3339Nano,v.StartDate);if e!=nil{continue};d=d.In(location);km:=distanceKM(v.Distance,v.DistanceUnit);if !d.Before(latestDate.AddDate(0,0,-7)){recent+=km}else{prior+=km}};if prior>0{loadRatio=recent/(prior/4)}}
  input:=readiness.Input{LoadRatio:loadRatio}
  if sleepNow!=nil{input.SleepHours=*sleepNow};if sleepBase!=nil{input.BaselineSleepHours=*sleepBase}
  if hrvNow!=nil{input.HRV=*hrvNow};if hrvBase!=nil{input.BaselineHRV=*hrvBase}
  if rhrNow!=nil{input.RestingHR=*rhrNow};if rhrBase!=nil{input.BaselineRestingHR=*rhrBase}
  out:=recoveryResponse{Result:readiness.Calculate(input),LatestSleepHours:sleepNow,BaselineSleepHours:sleepBase,LatestHRV:hrvNow,BaselineHRV:hrvBase,LatestRestingHR:rhrNow,BaselineRestingHR:rhrBase,UpdatedAt:latestDay}
  if loadRatio>0{out.LoadRatio=&loadRatio};writeJSON(w,http.StatusOK,out)
 }
}
