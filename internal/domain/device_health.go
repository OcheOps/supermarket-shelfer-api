package domain

import "time"

type DeviceHealth string

const (
	DeviceHealthy  DeviceHealth = "healthy"
	DeviceStale    DeviceHealth = "stale"
	DeviceOffline  DeviceHealth = "offline"
	DeviceNeverSeen DeviceHealth = "never_seen"
)

const (
	DeviceHealthyThreshold = 15 * time.Minute
	DeviceStaleThreshold   = 24 * time.Hour
)

func DeriveDeviceHealth(lastSeenAt *time.Time) DeviceHealth {
	if lastSeenAt == nil {
		return DeviceNeverSeen
	}
	age := time.Since(*lastSeenAt)
	if age < DeviceHealthyThreshold {
		return DeviceHealthy
	}
	if age < DeviceStaleThreshold {
		return DeviceStale
	}
	return DeviceOffline
}
