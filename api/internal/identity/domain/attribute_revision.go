package domain

type AttributeValueType string

const (
	AttributeValueTypeString  AttributeValueType = "string"
	AttributeValueTypeNumber  AttributeValueType = "number"
	AttributeValueTypeBoolean AttributeValueType = "boolean"
	AttributeValueTypeDate    AttributeValueType = "date"
)

type AttributeVisibility string

const (
	AttributeVisibilityPublic  AttributeVisibility = "public"
	AttributeVisibilityPrivate AttributeVisibility = "private"
	AttributeVisibilityAdmin   AttributeVisibility = "admin"
)
