// The dashboard's words for what its pages show: the one way they write a
// moment, the one way they write a duration, and the words they show for a
// value the read model stores as a code. The dashboard page design pass sets all three
// (docs/designs/dashboard-design.md, under "Rules for the page": labels in
// ordinary words and times written one way). It also holds the one rule the
// pages read an act's answer by, with what they say where it is not known
// whether the act was taken, and the colour of each state, and it makes the
// one shape a state word has. Nothing else in it touches a document, so
// testdata/page-words.test.js runs it under Node, holding the table of words
// to the read model's own lists of values.

var pageWords = (function () {
  "use strict";

  // stored is the words for every value the read model stores as a code and
  // the page shows, by what the value is. Every value of a list the read
  // model holds has words here, and a test fails on a value without them, so
  // a code can never reach the page as a word. Entry kinds and the merge
  // queue's modes and states are not here: the read model sends its own words
  // for each beside the code (an entry's label, a queue entry's label and
  // mode_label), and the page shows those.
  var stored = {
    // A run's stage (runstate.Phases), said after "in flight" or after how
    // the run ended.
    phase: {
      developing: "developing",
      checking: "running the checks",
      reviewing: "in review",
      integrating: "landing",
      completing: "recording that it landed",
      cleaning_up: "cleaning up after itself",
      complete: "finished"
    },
    // A kind of problem (readmodel.ProblemKinds), as the Problems section
    // names its groups and each problem's row says what it is.
    problem: {
      broken: "not working",
      stalled: "stalled",
      blocked: "waiting on a decision",
      degraded: "slowed",
      leftover: "cleanup after finished work"
    },
    // A program manager instance's status (readmodel.ProgramManagerStatus),
    // in the badge on its row and its report card.
    manager: {
      blocked: "blocked",
      stale: "behind on its passes",
      working: "working"
    },
    // Where a named epic stands (readmodel.EpicStates), the first line of its
    // card in Open epics, in the words `yoyo status` says it in.
    epic: {
      cancelled: "cancelled: you ended it before it was delivered",
      "delivered-integrated": "delivered, integrated: every member's change is on the target branch",
      "delivered-handed-over": "delivered, handed over: every change is approved, and at least one pull request is not merged",
      working: "working",
      "out-of-budget": "out of budget",
      "waiting-on-the-operator": "waiting on you",
      "blocked-outside-the-factory": "blocked outside the factory",
      "not-started": "not started",
      started: "started",
      closed: "closed"
    },
    // A work item's status as the tracker stores it, on the item's card. The
    // tracker keeps no closed list of its statuses, so these are the ones the
    // harness writes and reads.
    status: {
      open: "open",
      in_progress: "being worked on",
      blocked: "blocked",
      deferred: "deferred",
      closed: "closed"
    },
    // How far a message sent from a document's page has got
    // (readmodel.PassageSteps), on each message of the thread beside a passage.
    step: {
      "on-its-way": "On its way",
      "being-answered": "Being answered",
      answered: "Answered",
      "not-sent": "Not sent",
      "not-known-if-sent": "Not known if sent",
      "not-answered": "Not answered"
    }
  };

  // tones is the colour of the state word each of those values is drawn as
  // (docs/parts/dashboard-styles.md, State words): working is blue, waiting
  // amber, wrong red, landed green and plain grey. What waits on the operator
  // is red whatever its value says, which the page decides where it knows it.
  // A test fails on a value with none of the five.
  var tones = {
    phase: {
      developing: "working", checking: "working", reviewing: "working", integrating: "working",
      completing: "working", cleaning_up: "working", complete: "landed"
    },
    problem: { broken: "wrong", stalled: "wrong", blocked: "waiting", degraded: "waiting", leftover: "plain" },
    manager: { blocked: "waiting", stale: "wrong", working: "working" },
    epic: {
      cancelled: "plain", "delivered-integrated": "landed", "delivered-handed-over": "landed", working: "working",
      "out-of-budget": "wrong", "waiting-on-the-operator": "wrong", "blocked-outside-the-factory": "waiting",
      "not-started": "plain", started: "plain", closed: "plain"
    },
    status: { open: "plain", in_progress: "working", blocked: "waiting", deferred: "plain", closed: "plain" },
    step: {
      "on-its-way": "waiting", "being-answered": "working", answered: "landed",
      "not-sent": "wrong", "not-known-if-sent": "wrong", "not-answered": "wrong"
    }
  };

  // tone is the colour of one stored value's state word; a value the page has
  // no words for says nothing good or bad, so it is grey.
  function tone(list, value) {
    var named = tones[list];
    return named && Object.prototype.hasOwnProperty.call(named, value) ? named[value] : "plain";
  }

  // itemTones is the colour of a work item's state (readmodel.WorkItemStates),
  // by the detail where the detail has one of its own, and grey where neither
  // is here.
  var itemTones = {
    "worked-on": "working", approved: "working", stopped: "wrong", merged: "landed",
    paused: "waiting", "by-hand": "waiting", "handed-back": "waiting",
    "checks-answered": "wrong", unreadable: "wrong", "person-step": "wrong"
  };

  function itemTone(state, detail) {
    return itemTones[detail] || itemTones[state] || "plain";
  }

  // stateWord is a state in the one shape a state word has on every page, in
  // one of the five colours above.
  function stateWord(words, colour) {
    var word = document.createElement("span");
    word.className = "state-word tone-" + colour;
    word.textContent = words;
    return word;
  }

  // labelTones is the colour of each label on a document, by its state
  // (doccoverage.LabelStates). The words are the read model's.
  var labelTones = {
    planned: "plain", "partly-built": "waiting", built: "landed", "not-stated": "plain", "not-read": "wrong",
    disagrees: "waiting", behind: "wrong", "new-version": "working", "new-version-yours": "wrong",
    "being-built": "working"
  };

  function label(each) {
    return stateWord(each.says, labelTones[each.state] || "plain");
  }

  // passageTones is the colour of the word beside an agreed passage of a document
  // partly built, by its state (readmodel.PassageWordStates).
  var passageTones = { built: "landed", "partly-built": "waiting", planned: "plain", "not-known": "plain" };

  // passageWord is that word, in the read model's words, with an edge of its own
  // for each state (dashboard.css, .passage-word) and what it rests on behind it.
  function passageWord(each) {
    var word = document.createElement("span");
    word.className = "passage-mark passage-word passage-word-" + each.state + " tone-" + (passageTones[each.state] || "plain");
    return sentenceBehind(word, each.word, each.word + ". " + each.says);
  }

  // isYours says a label is of a new version that waits for the operator to
  // approve it.
  function isYours(each) {
    return each.state === "new-version-yours";
  }

  // What a page says before what a check found of a document: of one that
  // describes the code, the words of its label, and of a planned one, words
  // about the plan.
  var behindTheCode = "Behind the code";
  var wrongWithThePlan = "Found wrong with the plan";

  // foundUntrue is what the check that found a document untrue recorded
  // (readmodel.FoundUntrue): the reason, the date, and a link to the part of the
  // document it is about where one is recorded. to turns an address into the page's own.
  function foundUntrue(found, to) {
    var all = document.createDocumentFragment();
    all.appendChild(document.createTextNode(found.says + (found.at ? " Found " + moment(found.at) + "." : " No date was recorded.")));
    if (found.address) {
      var link = document.createElement("a");
      link.setAttribute("href", to(found.address));
      link.textContent = found.link;
      all.appendChild(document.createTextNode(" "));
      all.appendChild(link);
    }
    return all;
  }

  // shortLabel is a label in one short word, for a tree, with the whole phrase
  // behind it where the two differ.
  function shortLabel(each) {
    var word = stateWord("", labelTones[each.state] || "plain");
    if (each.short === each.says) {
      word.textContent = each.says;
      return word;
    }
    word.classList.add("tree-mark");
    return sentenceBehind(word, each.short, each.says);
  }

  // said is the words for one stored value of the given list, and, for a
  // value the page has no words for, a sentence saying so rather than the
  // code itself.
  function said(list, value) {
    var words = stored[list];
    if (words && Object.prototype.hasOwnProperty.call(words, value)) {
      return words[value];
    }
    return "a value the page has no words for";
  }

  // epicState is where an epic stands in one state word, as its card on the main
  // page and the page of a document it builds both say it. An epic whose state
  // could not be worked out is drawn as anything that could not be read.
  function epicState(epic) {
    var words = said("epic", epic.state);
    return epic.state
      ? stateWord(words.charAt(0).toUpperCase() + words.slice(1) + ".", tone("epic", epic.state))
      : stateWord("Where it stands could not be worked out", "wrong");
  }

  var months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

  function pad(number) {
    return (number < 10 ? "0" : "") + number;
  }

  function plural(number, noun) {
    return number + " " + (number === 1 ? noun : noun + "s");
  }

  // zoneOf is the short name of the reader's zone at a moment — PST, UTC — so
  // a time said on the page says which clock it is on.
  function zoneOf(when) {
    var parts = when.toLocaleTimeString("en-US", { timeZoneName: "short" }).split(" ");
    return parts[parts.length - 1];
  }

  // moment is the one way the page says a moment: in the reader's own zone
  // with the zone named, to the minute and never to the second, "14:05 PST"
  // for a moment on the same local day as today and "Dec 2, 14:05 PST" for one
  // on another, with the year after the day where the year differs. today is
  // the moment the page counts as now, which is when the reading was taken, so
  // a page drawn from one reading says it the same way on any day. A moment
  // nobody recorded is said as not recorded; text that is not a moment at all
  // is shown as it came.
  function moment(iso, today) {
    if (!iso || String(iso).indexOf("0001-") === 0) {
      return "not recorded";
    }
    var when = new Date(iso);
    if (isNaN(when.getTime())) {
      return String(iso);
    }
    var now = today ? new Date(today) : new Date();
    if (isNaN(now.getTime())) {
      now = new Date();
    }
    var clock = pad(when.getHours()) + ":" + pad(when.getMinutes()) + " " + zoneOf(when);
    if (when.getFullYear() === now.getFullYear() && when.getMonth() === now.getMonth() && when.getDate() === now.getDate()) {
      return clock;
    }
    var day = months[when.getMonth()] + " " + when.getDate();
    if (when.getFullYear() !== now.getFullYear()) {
      day += ", " + when.getFullYear();
    }
    return day + ", " + clock;
  }

  // duration is the one way the page says how long something took or has
  // stood, in words and in the two largest units that apply: "45 seconds",
  // "12 minutes", "2 hours 5 minutes", "3 days 4 hours". A duration below
  // zero is a record stamped ahead of the reading, and says so.
  function duration(seconds) {
    var whole = Math.floor(Number(seconds) || 0);
    if (whole < 0) {
      return "no time at all; its record is stamped ahead of this reading";
    }
    if (whole < 60) {
      return plural(whole, "second");
    }
    var minutes = Math.floor(whole / 60);
    if (minutes < 60) {
      return plural(minutes, "minute");
    }
    var hours = Math.floor(minutes / 60);
    if (hours < 24) {
      return plural(hours, "hour") + (minutes % 60 ? " " + plural(minutes % 60, "minute") : "");
    }
    var days = Math.floor(hours / 24);
    return plural(days, "day") + (hours % 24 ? " " + plural(hours % 24, "hour") : "");
  }

  // underIt is how many documents are directly under one, in short, from the
  // sentence the read model gives, such as "2 documents directly under it".
  function underIt(says) {
    return parseInt(says, 10) + " under it";
  }

  // shortCount is a count in few words, with the whole sentence behind it.
  function shortCount(short, whole) {
    var count = document.createElement("span");
    count.className = "tree-counts";
    return sentenceBehind(count, short, whole);
  }

  // sentenceBehind fills count with few words. The whole sentence behind them is
  // what a screen reader is given, and is shown while the pointer rests on them
  // or the keyboard is on them (dashboard.css, .tree-heard).
  function sentenceBehind(count, short, whole) {
    count.setAttribute("tabindex", "0");
    count.setAttribute("role", "note");
    var few = document.createElement("span");
    few.setAttribute("aria-hidden", "true");
    few.textContent = short;
    var sentence = document.createElement("span");
    sentence.className = "tree-heard";
    sentence.textContent = whole;
    count.appendChild(few);
    count.appendChild(sentence);
    return count;
  }

  // unreachable and unreadable are what each page says when its own reading gets
  // no answer from the dashboard, and when it gets one the page cannot read:
  // what happened, then what to do. Each starts in lower case and has no full stop,
  // because the pages put it inside sentences of their own.
  var unreachable = "the dashboard could not be reached, so it may have stopped; start it again with `yoyo start`, or the way you last started it, and if this page then asks for a token, paste your own or the one the dashboard printed when it started";
  var unreadable = "the dashboard answered, but this page could not read the answer; reload the page, and if that does not help, stop the dashboard and start it again";

  // actOutcome is the one rule for reading what became of an act, given the
  // fetch that sent it (docs/designs/one-dashboard.md, "When a request is sent
  // to a factory again"). It answers one of three: taken, the dashboard's
  // answer; refused, its reason, where the answer is JSON with an error and
  // without not_known, so nothing was done; or notKnown, what is known of why,
  // for every other failure, because the act may have been taken before the
  // answer was lost. status is the answer's, where there was one.
  function actOutcome(fetched) {
    return fetched.then(function (response) {
      var status = response.status;
      var unread = { notKnown: "The dashboard answered " + status + " " + response.statusText + ", and what it did could not be read from that.", status: status };
      return response.json().then(function (answer) {
        if (answer && response.ok) {
          return { taken: answer, status: status };
        }
        if (!answer || !answer.error) {
          return unread;
        }
        return answer.not_known ? { notKnown: answer.error, status: status } : { refused: answer.error, status: status };
      }, function () {
        return unread;
      });
    }, function (error) {
      return { notKnown: "No answer came from the dashboard (" + error.message + ").", status: 0 };
    });
  }

  // decisionNotKnown is what a page says of a decision that may or may not
  // have been recorded, as it reads the list of what waits again.
  function decisionNotKnown(decision, why) {
    return "It is not known whether your " + (decision.kind === "concern" ? "answer to " : "decision on ") + decision.id + " was recorded. The list of what waits on you is being read again: " +
      (decision.kind === "concern" ? "a question whose answer was recorded leaves it, and one still there can be answered again. " : "a recorded decision leaves it, and one still there can be taken again. ") + why;
  }

  // questionNotKnown is the same of a question about a decision, with the
  // command that shows the conversation it was put to.
  function questionNotKnown(decision, why) {
    return "It is not known whether your question was sent. " + (decision.ask_role === "product-manager"
      ? "`yoyo chat` shows the Lead Product Manager's conversation"
      : "`yoyo agent chat " + decision.ask_agent + "` shows the conversation it was put to") + ". What you wrote is kept here. " + why;
  }

  // turnOff turns a button off while an act is being sent, and turnOn brings it
  // back. doing, where given, is added to its words, so the button that was
  // pressed says what it is doing. It is off by aria-disabled, because disabled
  // would take the keyboard's focus from it, so whatever answers its press asks
  // isOff first.
  function turnOff(button, doing) {
    turnOn(button);
    button.setAttribute("aria-disabled", "true");
    if (doing) {
      button.setAttribute("data-words", button.textContent);
      button.textContent += " (" + doing + "…)";
    }
  }

  function turnOn(button) {
    var words = button.getAttribute("data-words");
    if (words !== null) {
      button.textContent = words;
      button.removeAttribute("data-words");
    }
    button.removeAttribute("aria-disabled");
  }

  function isOff(button) {
    return button.getAttribute("aria-disabled") === "true";
  }

  // stepLines is what a person can do about an entry (OperatorStep), one line
  // to the command or to each answer, each command whole and apart from the
  // words around it.
  function stepLines(step) {
    var lines = [];
    if (!step.question) {
      lines.push(step.command ? { command: step.command, says: step.does } : { says: "What you can do: " + step.does });
      return lines;
    }
    lines.push({ says: "It asks: " + step.question });
    (step.answers || []).forEach(function (answer) {
      lines.push({
        lead: answer.answer ? "To answer " + answer.answer + ", type" : "Type",
        command: answer.command,
        says: answer.causes || ""
      });
    });
    return lines;
  }

  return {
    stored: stored, tones: tones, said: said, epicState: epicState, tone: tone, itemTones: itemTones, itemTone: itemTone, stateWord: stateWord, labelTones: labelTones, label: label, passageTones: passageTones, passageWord: passageWord, shortLabel: shortLabel, isYours: isYours, behindTheCode: behindTheCode, wrongWithThePlan: wrongWithThePlan, foundUntrue: foundUntrue, moment: moment, duration: duration,
    underIt: underIt, shortCount: shortCount, stepLines: stepLines,
    unreachable: unreachable, unreadable: unreadable,
    actOutcome: actOutcome, decisionNotKnown: decisionNotKnown, questionNotKnown: questionNotKnown,
    turnOff: turnOff, turnOn: turnOn, isOff: isOff
  };
})();

if (typeof module !== "undefined" && module.exports) {
  module.exports = pageWords;
}
