package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Profile struct {
	ID                   int64   `json:"id"`
	Name                 string  `json:"name"`
	ActivityFocus        string  `json:"activity_focus"`
	DistanceUnit         string  `json:"distance_unit"`
	Timezone             string  `json:"timezone"`
	WeeklyRunGoal        int     `json:"weekly_run_goal"`
	WeeklyDistanceGoalKM float64 `json:"weekly_distance_goal_km"`
	LongRunGoalKM          float64 `json:"long_run_goal_km"`
	AnnualDistanceGoalKM float64 `json:"annual_distance_goal_km"`
	AnnualMilestoneKM    float64 `json:"annual_milestone_km"`
	OnboardingComplete   bool    `json:"onboarding_complete"`
	CreatedAt            string  `json:"created_at"`
	UpdatedAt            string  `json:"updated_at"`
}

func (s *Store) GetProfile(ctx context.Context) (Profile, error) {
	var p Profile
	err := s.db.QueryRowContext(ctx, `SELECT id, name, activity_focus, distance_unit, timezone,
		weekly_run_goal, weekly_distance_goal_km, long_run_goal_km, annual_distance_goal_km, annual_milestone_km, onboarding_complete, created_at, updated_at
		FROM profiles WHERE id = 1`).Scan(&p.ID, &p.Name, &p.ActivityFocus, &p.DistanceUnit, &p.Timezone,
		&p.WeeklyRunGoal, &p.WeeklyDistanceGoalKM, &p.LongRunGoalKM, &p.AnnualDistanceGoalKM, &p.AnnualMilestoneKM, &p.OnboardingComplete, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Profile{}, ErrNotFound
	}
	if err != nil {
		return Profile{}, fmt.Errorf("get profile: %w", err)
	}
	return p, nil
}

func (s *Store) UpdateProfile(ctx context.Context, p Profile) (Profile, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.ActivityFocus = "running"
	if p.Name == "" || len(p.Name) > 80 {
		return Profile{}, errors.New("name is required and must be at most 80 characters")
	}
	if p.DistanceUnit != "km" && p.DistanceUnit != "mi" {
		return Profile{}, errors.New("distance unit must be km or mi")
	}
	if _, err := time.LoadLocation(p.Timezone); err != nil {
		return Profile{}, errors.New("timezone must be a valid IANA timezone")
	}
	if p.WeeklyRunGoal < 1 || p.WeeklyRunGoal > 14 {
		return Profile{}, errors.New("weekly run goal must be between 1 and 14")
	}
	if p.WeeklyDistanceGoalKM < 0 || p.WeeklyDistanceGoalKM > 1000 {
		return Profile{}, errors.New("weekly distance goal must be between 0 and 1000 km")
	}
	if p.LongRunGoalKM < 0 || p.LongRunGoalKM > 1000 {
		return Profile{}, errors.New("long run goal must be between 0 and 1000 km")
	}
	if p.AnnualDistanceGoalKM < 0 || p.AnnualDistanceGoalKM > 100000 {
		return Profile{}, errors.New("annual distance goal must be between 0 and 100000 km")
	}
	if p.AnnualMilestoneKM < 0 || p.AnnualMilestoneKM > 100000 {
		return Profile{}, errors.New("annual milestone interval must be between 0 and 100000 km")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `UPDATE profiles SET name=?, activity_focus=?, distance_unit=?, timezone=?,
		weekly_run_goal=?, weekly_distance_goal_km=?, long_run_goal_km=?, annual_distance_goal_km=?, annual_milestone_km=?, updated_at=? WHERE id=1`,
		p.Name, p.ActivityFocus, p.DistanceUnit, p.Timezone, p.WeeklyRunGoal,
		p.WeeklyDistanceGoalKM, p.LongRunGoalKM, p.AnnualDistanceGoalKM, p.AnnualMilestoneKM, now)
	if err != nil {
		return Profile{}, fmt.Errorf("update profile: %w", err)
	}
	return s.GetProfile(ctx)
}

// CompleteOnboarding marks the initial profile and ingestion setup as complete.
func (s *Store) CompleteOnboarding(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "UPDATE profiles SET onboarding_complete=1, updated_at=? WHERE id=1", time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("complete onboarding: %w", err)
	}
	return nil
}
