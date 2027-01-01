package task

// The states of a work, besides those of a task.
const (
	GoalSuggested State = "goal suggested"
	AgentWanted   State = "agent suggested"
	NextUp        State = "next is open"     // no task is unfinished, and something is left
	Unheard       State = "tell it to go on" // see Work.Unheard
	// with an open pull request
	Feedback    State = "feedback" // it has news from GitHub that its agent did not take in
	Hearing     State = "news from github"
	ReadyToSend State = "ready to send"
	MayMerge    State = "approved"
	OthersWrote State = "others wrote" // see Point.Held
)

// Who is whose move it is (ADR 0029): who has to act before anything else happens.
type Who string

const (
	Agent     Who = "agent"     // it works, or is about to
	Overdrive Who = "overdrive" // it starts the agent when there is room, or when something is over
	Lead      Who = "lead"      // the lead of the whole answers first
	Owner     Who = "owner"
	Others    Who = "others" // people or checks on GitHub, or a pull request of somebody else
	Nobody    Who = "nobody" // it is over
)

// moves says for each state who acts. A state that is not here is an error that a test finds: the owner would
// have to notice by themselves that something waits for them, or be called for nothing.
var moves = map[State]Who{
	Starting: Agent, Working: Agent, Reviewing: Agent, Checking: Agent, BeingCorrected: Agent, Answered: Agent,
	Hearing: Agent, Leading: Agent,
	Queued: Overdrive, Limited: Overdrive, Helped: Overdrive, Soon: Overdrive, Gathering: Overdrive, Unknown: Overdrive,
	AskedLead: Lead, LeadFirst: Lead, LeadLooks: Lead,
	PullRequest: Others, Merging: Others, Awaiting: Others,
	Finished: Nobody, Discarded: Nobody, Unchanged: Nobody,

	Unfinished: Owner, Permission: Owner, Question: Owner, Done: Owner, Reviewed: Owner, Stopped: Owner,
	Interrupted: Owner, Gone: Owner, Merged: Owner, Declined: Owner, YourTurn: Owner, Lacking: Owner, LineAsks: Owner,
	GoalSuggested: Owner, AgentWanted: Owner, NextUp: Owner, Unheard: Owner, Feedback: Owner, ReadyToSend: Owner,
	MayMerge: Owner, OthersWrote: Owner,
}

// Move is who has to act when something stands so. HasMove says whether that is written down.
func (s State) Move() Who {
	if who, ok := moves[s]; ok {
		return who
	}
	return Owner
}

func (s State) HasMove() bool { _, ok := moves[s]; return ok }
