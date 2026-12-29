// Package tools defines the read-only upcloud-ai tools and their registry.
//
// Each tool is a typed [Tool], defined once and served by both front-ends.
// [Entry] erases the types so tools of different types fit in one
// [Registry]. Errors are mapped to model-friendly messages in one place.
package tools
