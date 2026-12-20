# Guardian user test script (10 non-technical participants)

Status: **not yet run.** This is the script and plan for 10 sessions. Record
real sessions only in `docs/USER-TEST-NOTES.md`; do not fill it with guesses
or placeholder results.

## Goal

Find out whether a non-technical person can, without help:

1. Install and open Guardian with no terminal step.
2. Run the check and understand the verdict in plain words.
3. Fix what is open, verify it from outside, and undo it.
4. Understand Keep watching, notifications and what stays free.
5. Say correctly what leaves their computer and what Guardian does not do.

We are testing the product, not the person. If they get stuck, the product
has a problem to fix.

## Participants (10 slots)

- Adults who run a home or small-office Wi-Fi network.
- Non-technical: they do not work in IT or security, and have never used a
  terminal or set up port forwarding. Ask in the screener, without
  judgement: "Have you ever used a command line or changed port forwarding
  on a router?"
- Mix of Windows, macOS and Linux (at least 2 each where possible), a mix of
  ages and devices, and at least 3 people who use local AI tools or smart
  home devices.
- Recruit 12 to allow for 2 no-shows. Do not test friends who built or
  already saw Guardian.

## Plain consent note (read aloud, then give a copy)

> Thank you for helping test Guardian. It is a free app that checks a home
> network for things the internet can reach.
>
> This is a test of the app, not of you. There are no right or wrong
> answers. You can stop at any time, and you can skip any question.
>
> I will watch how you use it and take notes. I will not record your screen
> or audio unless you say yes separately. I will not write down your name,
> Wi-Fi name, addresses or device details. Notes will use a participant
> code such as P01.
>
> If you use your own network, only do this if you own it or have permission.
> Otherwise we will use the app's sample network. Nothing is uploaded from
> your computer except the port numbers and random code used by the outside
> check.
>
> You do not have to buy anything, and nothing here is a sales pitch.
>
> Do you have any questions? Do you agree to take part?

Record consent as: participant code, date, consent given (yes/no),
recording allowed (yes/no). Do not collect signatures with real names on
the shared notes file.

## Session setup (35–40 minutes)

- Facilitator plus one note-taker if possible. One person talks; one writes.
- Give the participant the installer for their OS (unsigned build from the
  CI artifact or a future release). Do not pre-install it.
- Use the sample network fixture unless the participant explicitly chooses
  their own network and confirms they own it. If a real finding appears,
  pause and explain before touching anything.
- Have a timer ready. Note the time for each task.
- Do not touch the mouse or keyboard. Do not point. Do not use product
  words they have not seen.
- Ask them to think aloud: "Tell me what you are looking at and what you
  expect to happen."
- If stuck for more than 2 minutes, ask a neutral prompt ("What would you
  try next?") and mark the task as "stuck". Only help after that, and note
  what help was needed.

## Tasks

Mark each task **unaided / hinted / stuck / failed** and write one concrete
observation. Time each task.

### T1. Install and open (target: under 3 minutes)

- Say: "Please install Guardian and open it the way you normally would."
- Watch: Do they find the installer? On macOS do they approve once in
  System Settings > Privacy & Security > Open Anyway? On Windows do they get
  through SmartScreen with More info > Run anyway? Does any terminal appear?
- Success: Guardian window is open with no terminal, no browser address bar
  and no account screen. They can say why the computer asked for approval
  once.

### T2. First check (target: under 2 minutes)

- Say: "Start a check. Tell me what you think it is doing."
- Watch: Do they understand the consent checkbox before ticking it? Can
  they find **Check my network**? Do they read the progress steps?
- Success: They tick consent, start the check, and can say in their own
  words what it is looking at.

### T3. Understand the verdict

- Show the results screen. Ask: "What is Guardian telling you? Is anything
  wrong? What would you do next?"
- Watch: Do they read the big verdict sentence and the reading tile? Do
  they need "Show technical details"? Which words do they stumble on?
- Success: They say one thing is open or can be reached from the internet
  (a camera on the Wi-Fi), and that they would fix it. They do not need
  jargon to explain it.

### T4. Fix it and verify

- Say: "Close the problem the way you would if you were at home."
- Watch: Do they find **Fix it for me**? Do they notice the result change
  to "Closed. Checked from the internet."? Can they explain what "checked
  from the internet" means?
- Success: They press Fix it for me, wait for the result, and say the
  problem is closed and confirmed from outside.

### T5. Undo and guided steps

- Say: "Suppose that fix broke your camera. What would you do?" Then:
  "Suppose Guardian could not fix the next one. How would you find out
  what to do?"
- Watch: Do they find **What I did** and **Undo**? Do they find **Show me
  how** and read the steps? Do the steps feel usable without a terminal?
- Success: They find Undo and explain it reverses the change. They find
  Show me how and say the steps tell them what to click in their router.

### T6. Keep watching, notifications and price

- Say: "You want Guardian to keep an eye on this. Show me how, and tell me
  what happens when you close the window."
- Watch: Do they find **Keep watching**? Do they set how often? Do they
  understand closing the window hides it to the tray while it keeps
  running? Do they believe it costs money? Do they find the notification
  option?
- Success: They turn watching on, understand it runs in the tray, and say
  it is free (no payment or trial prompt). They can say what a message
  would tell them.

### T7. Privacy and honesty

- Ask: "What information do you think leaves your computer? And what would
  you tell a friend this app does not do?"
- Watch: Do they expect an account or cloud upload? Do they think it is
  antivirus?
- Success: They say no account or telemetry, that only port numbers and a
  random code go to the outside checker, and that it is not antivirus and
  does not read files or scan other people's networks.

### Optional T8. Start at login and quit

- Only if time allows: "Make Guardian start when you sign in, then quit
  it completely."
- Success: They find the start-at-login option and Quit Guardian from the
  tray/menu bar.

## Questions after the tasks

Ask open questions first. Do not defend the product. Write answers close to
their words.

1. In your own words, what does Guardian do?
2. What was the first thing that confused you?
3. Was there any word or label you did not understand? Which one?
4. Did anything feel unsafe or too much like a scam?
5. What did you think about the price? What would you expect to pay, if
   anything?
6. If Pro added multiple networks, exportable history and priority fix
   recipes, would that feel fair given what is free? Why?
7. Would you recommend it to a friend or family member? What would you say?
8. What would stop you from using it again next week?
9. Anything else we should know?

## Success criteria (targets for the 10 sessions)

- **Install:** 8 of 10 open Guardian unaided within 5 minutes of starting,
  with zero terminal use.
- **Verdict:** 8 of 10 explain the verdict in plain words without help.
- **Fix:** 7 of 10 complete Fix it for me and understand the outside check
  unaided.
- **Undo:** 7 of 10 find Undo and say what it does.
- **Free and watching:** 8 of 10 know Keep watching and notifications are
  free, and that closing the window keeps it running.
- **Privacy:** 7 of 10 say no account or telemetry and that only port
  numbers and a random code leave the computer.
- **Blockers:** zero participants blocked by a crash, a blank window, a
  terminal prompt or a required account.
- **Jargon:** every unexplained term is logged; any term mentioned by 3 or
  more participants becomes a copy fix.

## After each session

- Fill one slot in `docs/USER-TEST-NOTES.md` within an hour while memory is
  fresh.
- Separate observation from interpretation. Use quotes, not summaries, for
  confusion points.
- Mark severity: blocker (cannot continue), major (needs help), minor
  (friction but succeeds), note (idea or nice-to-have).
- Do not edit `feature_list.json` or `progress.md` from this kit; the
  orchestrator records results after the sessions are done.
