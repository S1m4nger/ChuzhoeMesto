package cases

const (
	Draft            = "draft"
	Ready            = "ready"
	Submitted        = "submitted_by_user"
	ResponseRecorded = "external_response_recorded"
)

func CurrentRevision(current, requested int) bool {
	return requested > 0 && current == requested
}

func IsSubmissionMark(status string) bool {
	return status == Submitted || status == ResponseRecorded
}

func CanRecordSubmissionMark(current, next string) bool {
	return (current == Ready && next == Submitted) || (current == Submitted && next == ResponseRecorded)
}
