package natsjs

import (
	"strings"
	"unicode"
)

const (
	jobDispatchSubject = "judgify.jobs.dispatch.requested"
	eventSubjectRoot   = "judgify.events."
	parkingSubjectRoot = "judgify.parking."
)

// EventSubject maps a code-owned event type to its stable NATS subject.
func EventSubject(eventType string) string {
	if eventType == "" || strings.TrimSpace(eventType) != eventType {
		return ""
	}
	for _, part := range strings.Split(eventType, ".") {
		if part == "" {
			return ""
		}
		for _, character := range part {
			if !unicode.IsLower(character) && !unicode.IsDigit(character) && character != '_' && character != '-' {
				return ""
			}
		}
	}
	return eventSubjectRoot + eventType
}

func JobDispatchSubject() string { return jobDispatchSubject }

func ParkingSubject(name string) string {
	if name == "" || strings.TrimSpace(name) != name {
		return ""
	}
	for _, part := range strings.Split(name, ".") {
		if part == "" {
			return ""
		}
		for _, character := range part {
			if !unicode.IsLower(character) && !unicode.IsDigit(character) && character != '_' && character != '-' {
				return ""
			}
		}
	}
	return parkingSubjectRoot + name
}
