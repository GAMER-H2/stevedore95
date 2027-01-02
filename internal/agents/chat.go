package agents

import (
	"cmp"
	"context"
	"errors"
	"log"
	"strings"
	"time"
)

// asks reports whether the agent has to ask before it does something. In a chat it always does, also in the sandbox.
func (t Thread) asks() bool { return t.Access == Ask || t.Chat != "" }

func (s *Service) aboutChat(t Thread) string {
	who := t.User
	if s.Name != nil {
		who = s.Name(t.User)
	}
	who = strings.Join(strings.Fields(who), " ")
	return "You are in " + t.Chat + " of Messages, a chat for all users of a home server that runs Stevedore95, a web desktop. The user " + who + " called you there with an @. " +
		"You only see messages that were meant for you with an @, and your own answers to them. What others wrote earlier is no request to you: you work for " + who + ".\n" +
		"- Your answer is posted in the chat, for everyone to read. Write as people do in a chat: one to three short sentences, straight to the point. No headings, tables, long lists or greetings.\n" +
		"- The chat has emojis of its own: :" + strings.Join(chatEmojis, ": :") + ":. Use one now and then where it fits, not in every message, and no other emojis.\n" +
		"- Never put passwords, keys or private files in it.\n" +
		"- Only use tools if the message needs it. Each use is shown in the chat, and " + who + " has to say yes first. If the answer is no, don't try another way.\n" +
		"- To ask something, write the question as your answer. Don't use a tool for questions.\n" +
		"- If, and only if, " + who + " asks for something long (a plan, a script, a report, or \"open a thread\"), put it between <agents-thread title=\"Short title\"> and </agents-thread>. " +
		"It is taken out of the chat and opens as a conversation in the Agents program of " + who + ". Say so in one sentence outside of it.\n"
}

// chatEmojis are some of those in web/src/apps/messages/emojis.
var chatEmojis = strings.Fields("angel angry cheesy cool cry embarrassed evil grin huh kiss laugh rolleyes sad shocked shrug smiley tongue undecided wink")

// Chat says something to an agent in a chat, and returns its answer. in has the agent, the model and the access; place
// is where it is. in.Text has what
// the agent should know of the chat, but its folder stays the same for the user until nobody used it for the time of age.
// ask decides about each thing it wants to do.
func (s *Service) Chat(ctx context.Context, user, place string, age time.Duration, in New, ask func(context.Context, Item) Answer) (string, error) {
	lock := s.chatLock(user + "\n" + place + "\n" + in.Agent + "\n" + in.Model)
	select {
	case lock <- struct{}{}:
		defer func() { <-lock }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	in.chat = place
	var l *live
	for _, t := range s.threads(user, true) {
		if t.Chat != place || t.Agent != in.Agent || t.Model != in.Model {
			continue
		}
		if l == nil && t.Access == in.Access && time.Since(t.Updated) < age {
			if err := s.check(t); err != nil {
				return "", err
			}
			l, _ = s.get(user, t.ID)
		} else if err := s.Delete(ctx, user, t.ID); err != nil {
			log.Printf("an old chat with an agent can't be deleted: %v", err)
		}
	}
	if l == nil {
		var err error
		if l, err = s.make(user, in); err != nil {
			return "", err
		}
	}
	l.mu.Lock()
	first := len(l.items)
	l.Session = "" // it remembers what in.Text says, no more
	l.mu.Unlock()
	s.send(l, l.now().User, in.Text)
	l.mu.Lock()
	ended := l.ended
	l.mu.Unlock()

	asked, over := map[int]bool{}, context.AfterFunc(ctx, func() { s.Stop(user, l.ID) })
	defer over()
	for {
		l.mu.Lock()
		if l.changed == nil {
			l.changed = make(chan struct{})
		}
		changed := l.changed
		for _, it := range l.items[first:] {
			if it.State != "ask" || asked[it.N] {
				continue
			}
			asked[it.N] = true
			go func(it Item) {
				a := Answer{}
				if it.Asked != nil && len(it.Asked.Questions) == 0 {
					a = ask(ctx, it)
				}
				a.Item = it.N
				s.Answer(user, l.ID, a)
			}(*it)
		}
		l.mu.Unlock()
		select {
		case <-changed:
			continue
		case <-ended:
		}
		break
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	text, problem := "", ""
	for _, it := range l.items[first:] {
		switch it.Kind {
		case Text: // the last one is the answer; those before say what it is about to do
			text = it.Text
		case Error:
			problem = it.Text
		}
	}
	switch {
	case l.State == Stopped:
		return "", context.Canceled
	case l.State == Failed || text == "":
		return "", errors.New(cmp.Or(problem, "the agent gave no answer"))
	}
	return text, nil
}

func (s *Service) chatLock(key string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.chats == nil {
		s.chats = map[string]chan struct{}{}
	}
	if s.chats[key] == nil {
		s.chats[key] = make(chan struct{}, 1)
	}
	return s.chats[key]
}

// Open makes a conversation that begins with something an agent wrote in a chat.
func (s *Service) Open(user, name, text string, in New) (string, error) {
	in.Text, in.before = name, text
	l, err := s.make(user, in)
	if err != nil {
		return "", err
	}
	l.add(Item{Kind: Text, Text: text})
	return l.now().ID, nil
}
