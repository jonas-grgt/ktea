package main

import (
	"fmt"
	"strings"
	"time"

	"golang.org/x/exp/rand"
)

// feedbackSchemaV2 adds a long list of comments to FeedbackReceived, so the payloads of
// dev.customer.feedback.avro span many pages in the record details. Both fields have defaults,
// so it is a backward compatible evolution of the first version.
const feedbackSchemaV2 = `
{
	"type": "record",
	"name": "FeedbackReceived",
	"namespace": "io.jonasg.ktea.customer",
	"doc": "Schema for the FeedbackReceived event.",
	"fields": [
		{"name": "id", "type": "string", "doc": "Unique identifier for the feedback."},
		{"name": "customerId", "type": "string", "doc": "Unique identifier for the customer."},
		{"name": "feedback", "type": "string", "doc": "Content of the feedback provided by the customer."},
		{"name": "feedbackDate", "type": "string", "doc": "Date when the feedback was provided, in ISO 8601 format."},
		{"name": "rating", "type": "int", "default": 5, "doc": "Rating from 1 to 5."},
		{"name": "comments", "default": [], "doc": "Follow-up comments on the feedback.", "type": {
			"type": "array",
			"items": {
				"type": "record",
				"name": "FeedbackComment",
				"fields": [
					{"name": "author", "type": "string"},
					{"name": "postedAt", "type": "string"},
					{"name": "text", "type": "string"},
					{"name": "tags", "type": {"type": "array", "items": "string"}}
				]
			}
		}}
	]
}
`

var (
	feedbackSentences = []string{
		"The checkout flow was smooth and quick.",
		"Support answered within a few minutes.",
		"The parcel arrived a day earlier than promised.",
		"I could not find the invoice in my account.",
		"The mobile app logged me out twice today.",
		"Packaging was sturdy and easy to recycle.",
		"Prices on the website differ from the ones in the store.",
		"Please add more payment options.",
		"The search results were not relevant to what I typed.",
		"Everything worked as expected, thank you.",
		"The size chart was confusing and I ordered the wrong size.",
		"Loved the new dashboard, it is much faster.",
	}
	// keywords turn up here and there, so a search has matches scattered over the whole payload
	feedbackKeywords = []string{"FAILED payment", "refund requested", "delivery delayed", "escalated to manager"}
	feedbackTags     = []string{"shipping", "payment", "app", "support", "pricing", "website", "returns", "quality"}
	feedbackAuthors  = []string{"alice", "bob", "carol", "dave", "erin", "frank"}
)

// newFeedbackEvent creates a FeedbackReceived event. Most have dozens of comments, a few
// have none or only a handful, like real traffic.
func newFeedbackEvent(id string) (string, interface{}) {
	count := 30 + rand.Intn(40)
	if rand.Intn(5) == 0 {
		count = rand.Intn(4)
	}
	now := time.Now()
	comments := make([]interface{}, count)
	for i := range comments {
		tags := make([]interface{}, 2+rand.Intn(3))
		for j := range tags {
			tags[j] = feedbackTags[rand.Intn(len(feedbackTags))]
		}
		comments[i] = map[string]interface{}{
			"author":   feedbackAuthors[rand.Intn(len(feedbackAuthors))],
			"postedAt": now.Add(-time.Duration(count-i) * time.Hour).Format(time.RFC3339),
			"text":     feedbackText(2 + rand.Intn(3)),
			"tags":     tags,
		}
	}
	return id, map[string]interface{}{
		"id":           id,
		"customerId":   fmt.Sprintf("customer-%04d", rand.Intn(5000)),
		"feedback":     feedbackText(3),
		"feedbackDate": now.Format(time.RFC3339),
		"rating":       1 + rand.Intn(5),
		"comments":     comments,
	}
}

// feedbackText joins random sentences, one in six of them with a keyword.
func feedbackText(sentences int) string {
	parts := make([]string, sentences)
	for i := range parts {
		parts[i] = feedbackSentences[rand.Intn(len(feedbackSentences))]
		if rand.Intn(6) == 0 {
			parts[i] += " Note: " + feedbackKeywords[rand.Intn(len(feedbackKeywords))] + "."
		}
	}
	return strings.Join(parts, " ")
}
