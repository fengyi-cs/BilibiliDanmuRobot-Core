// Package reply normalizes a raw AI/robot reply string into one or more danmu
// segments ready to be enqueued for sending.
//
// It performs cleanup only — persona name substitution, removal of face
// placeholders, and splitting on the explicit "{br}" separator. It deliberately
// does NOT enforce any length limit: the send layer (logic.StartSendBullet)
// already chunks every outgoing message by Config.DanmuLen, so truncating here
// would double-cut replies.
package reply

import (
	"regexp"
	"strings"
)

// faceRe strips Bilibili face placeholders like "{face:xxx}" from replies.
var faceRe = regexp.MustCompile(`\{face\:.*\}`)

// Split normalizes content into danmu segments.
//
//	robotName – replaces the literal persona token "菲菲" so replies address the
//	            bot by its configured name. When empty, no substitution is done.
//
// The result is the content with substitutions applied, split on "{br}". It
// always returns at least one element (possibly empty) to mirror strings.Split.
func Split(content, robotName string) []string {
	if robotName != "" {
		content = strings.ReplaceAll(content, "菲菲", robotName)
	}
	content = faceRe.ReplaceAllString(content, "")
	return strings.Split(content, "{br}")
}
