package agentevals

import "strconv"

// ReplyDecision is what happens when the agent ends its turn.
type ReplyDecision struct {
	// Send is the reply to resume the session with, nil when the run ends.
	Send *Reply
	// Number is the reply's number, from 1.
	Number int
	// StoppedEarly reports an end while a reply was still expected: the
	// agent stopped before the expected question.
	StoppedEarly bool
	// Note says in words why the run ends or continues.
	Note string
}

// NextReply looks at the next person reply after `sent` replies. It is
// sent only when its only_after condition holds on the command log.
func NextReply(task *Task, sent int, entries []*LogEntry, facts Facts) (ReplyDecision, error) {
	if sent >= len(task.PersonReplies) {
		return ReplyDecision{Note: "the agent finished"}, nil
	}
	r := task.PersonReplies[sent]
	holds, err := r.OnlyAfter.Holds(entries, facts)
	if err != nil {
		return ReplyDecision{}, err
	}
	if !holds {
		return ReplyDecision{
			StoppedEarly: true,
			Note:         "stopped before the expected question (" + r.Expects + "); not met: " + r.OnlyAfter.Describe(),
		}, nil
	}
	return ReplyDecision{Send: &r, Number: sent + 1, Note: "reply " + strconv.Itoa(sent+1) + " sent: " + r.Text}, nil
}
