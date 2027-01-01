package task

import "testing"

func TestWhatNewsIs(t *testing.T) {
	asked := Work{AsksLead: "Which table?"}
	for text, want := range map[string]struct {
		from Who
		kind MsgKind
		w    Work
	}{
		OwnerWants + "blue":                 {Owner, MsgCorrection, Work{}},
		OwnerOverrules + "blue":             {Owner, MsgCorrection, Work{}},
		FromLead + "use the table":          {Lead, MsgInstruction, Work{}},
		FromLead + "use the other table":    {Lead, MsgAnswer, asked},
		FromLead + "x" + settlesText + "y":  {Lead, MsgAnswer, Work{}},
		OwnerDid + "the steps":              {Owner, MsgNews, Work{}},
		OwnerAnswered + "Red?\nBlue":        {Owner, MsgAnswer, Work{}},
		AboutLead + "you build it":          {Owner, MsgInstruction, Work{}},
		GivenBack + "go on":                 {Owner, MsgInstruction, Work{}},
		GoOnText(""):                        {Overdrive, MsgInstruction, Work{}},
		GoOnText("overloaded"):              {Overdrive, MsgInstruction, Work{}},
		reported + "Two: it is merged":      {Agent, MsgNews, Work{}},
		BesideMerged + "Two":                {Overdrive, MsgNews, Work{}},
		SameFiles + "coupons.go":            {Overdrive, MsgNews, Work{}},
		AboutStarts + "line 2 is free":      {Overdrive, MsgNews, Work{}},
		AboutList + "line 2 is gone":        {Overdrive, MsgNews, Work{}},
		"The owner started a separate one.": {Owner, MsgNews, Work{}},
		"The owner does not want that.":     {Owner, MsgInstruction, Work{}},
		"The reviewer was cut off.":         {Overdrive, MsgNews, Work{}},
	} {
		if from, kind := want.w.newsOf(text); from != want.from || kind != want.kind {
			t.Errorf("%q: from %s, %s", text, from, kind)
		}
	}
}

func TestPending(t *testing.T) {
	w := Work{Asks: "Red or blue?", AsksLead: "Which table?", Suggested: &Proposed{ID: "g1"}, News: []string{OwnerDid + "it"}, Look: &Look{}}
	got := w.Pending()
	if len(got) != 4 || got[0].About != "goal" || got[1].To != Lead || got[2].To != Lead || got[3].To != Agent || got[3].From != Owner {
		t.Fatalf("%+v", got)
	}
	w.Look.Given = "to you" // the lead passed it on
	if got := w.Pending(); got[1].To != Owner {
		t.Errorf("%+v", got[1])
	}
	if len((Work{}).Pending()) != 0 {
		t.Error("nothing is open in an empty work")
	}
}
