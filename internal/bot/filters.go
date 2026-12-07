package bot

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/tgutil"
)

var btnURLRe = regexp.MustCompile(`(\[([^\[]+?)\]\((buttonurl|buttonalert):(?:/{0,2})(.+?)(:same)?\))`)

// parseButtons = utils.parser: pulls [text](buttonurl:..) markers out of a message.
func parseButtons(text, keyword string) (string, Keyboard, []string) {
	if strings.Contains(text, "buttonalert") {
		text = strings.NewReplacer("\n", `\n`, "\t", `\t`).Replace(text)
	}
	var kb Keyboard
	var alerts []string
	var note strings.Builder
	prev, i := 0, 0
	for _, m := range btnURLRe.FindAllStringSubmatchIndex(text, -1) {
		esc, chk := 0, m[2]-1
		for chk > 0 && text[chk] == '\\' {
			esc++
			chk--
		}
		if esc%2 != 0 {
			note.WriteString(text[prev:chk])
			prev = m[2] - 1
			continue
		}
		note.WriteString(text[prev:m[2]])
		prev = m[3]
		label, kind, target := text[m[4]:m[5]], text[m[6]:m[7]], text[m[8]:m[9]]
		same := m[10] >= 0 && m[11] > m[10]
		var b Btn
		if kind == "buttonalert" {
			b = CB(label, fmt.Sprintf("alertmessage:%d:%s", i, keyword))
			i++
			alerts = append(alerts, target)
		} else {
			b = URL(label, strings.ReplaceAll(target, " ", ""))
		}
		if same && len(kb) > 0 {
			kb[len(kb)-1] = append(kb[len(kb)-1], b)
		} else {
			kb = append(kb, Row(b))
		}
	}
	note.WriteString(text[prev:])
	return note.String(), kb, alerts
}

// ── stored button format (Python repr, so old filters keep working) ───────────
func pyQuote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, "'", `\'`, "\n", `\n`).Replace(s) + "'"
}

func encodeButtons(kb Keyboard) string {
	if len(kb) == 0 {
		return "[]"
	}
	var rows []string
	for _, r := range kb {
		var bs []string
		for _, b := range r {
			s := "pyrogram.types.InlineKeyboardButton(text=" + pyQuote(b.Text)
			if b.URL != "" {
				s += ", url=" + pyQuote(b.URL)
			}
			if b.Data != "" {
				s += ", callback_data=" + pyQuote(b.Data)
			}
			bs = append(bs, s+")")
		}
		rows = append(rows, "["+strings.Join(bs, ", ")+"]")
	}
	return "[" + strings.Join(rows, ", ") + "]"
}

// decodeButtons reads that repr back.
func decodeButtons(s string) Keyboard {
	var kb Keyboard
	var row []Btn
	i := 0
	for {
		j := strings.Index(s[i:], "InlineKeyboardButton(")
		if j < 0 {
			break
		}
		between := s[i : i+j]
		if i > 0 && strings.Contains(between, "]") && len(row) > 0 {
			kb = append(kb, row)
			row = nil
		}
		k := i + j + len("InlineKeyboardButton(")
		b := Btn{}
		for k < len(s) && s[k] != ')' {
			for k < len(s) && (s[k] == ' ' || s[k] == ',') {
				k++
			}
			eq := strings.IndexByte(s[k:], '=')
			if eq < 0 {
				k = len(s)
				break
			}
			name := strings.TrimSpace(s[k : k+eq])
			k += eq + 1
			if k >= len(s) {
				break
			}
			var val string
			if s[k] == '\'' || s[k] == '"' {
				q := s[k]
				k++
				var sb strings.Builder
				for k < len(s) && s[k] != q {
					if s[k] == '\\' && k+1 < len(s) {
						k++
						switch s[k] {
						case 'n':
							sb.WriteByte('\n')
						default:
							sb.WriteByte(s[k])
						}
						k++
						continue
					}
					sb.WriteByte(s[k])
					k++
				}
				k++
				val = sb.String()
			} else {
				st := k
				for k < len(s) && s[k] != ',' && s[k] != ')' {
					k++
				}
				val = s[st:k]
			}
			switch name {
			case "text":
				b.Text = val
			case "url":
				b.URL = val
			case "callback_data":
				b.Data = val
			}
		}
		row = append(row, b)
		i = k + 1
	}
	if len(row) > 0 {
		kb = append(kb, row)
	}
	return kb
}

// ── matching ───────────────────────────────────────────────────────────────────
// manualFilters answers a message that matches a stored filter. text != "" overrides the message text.
// Returns true when a filter matched.
func (a *App) manualFilters(m *Msg, text string) bool {
	if text == "" {
		text = m.Text
	}
	ctx := a.ctx()
	kws := db.GetFilters(ctx, m.ChatID)
	sort.Slice(kws, func(i, j int) bool { return len(kws[i]) > len(kws[j]) })
	replyTo := m.ID
	if m.ReplyToID != 0 {
		replyTo = m.ReplyToID
	}
	for _, kw := range kws {
		re, err := regexp.Compile(`(?i)( |^|[^\w])` + regexp.QuoteMeta(kw) + `( |$|[^\w])`)
		if err != nil || !re.MatchString(text) {
			continue
		}
		f := db.FindFilter(ctx, m.ChatID, kw)
		if f == nil {
			continue
		}
		reply := strings.NewReplacer(`\n`, "\n", `\t`, "\t").Replace(f.Reply)
		var kb Keyboard
		if f.Btn != "" && f.Btn != "[]" && f.Btn != "None" {
			kb = decodeButtons(f.Btn)
		}
		var err2 error
		if f.File == "None" || f.File == "" {
			_, err2 = a.T.Send(m.ChatID, reply, kb, SendOpts{ReplyTo: replyTo, NoPreview: true})
		} else {
			_, err2 = a.T.SendCached(m.ChatID, f.File, reply, kb, SendOpts{ReplyTo: replyTo})
		}
		if err2 != nil {
			a.logf("filter reply failed: %v", err2)
		}
		return true
	}
	return false
}

// ── commands ───────────────────────────────────────────────────────────────────
// splitQuotes: first word, or a quoted phrase, then the rest.
func splitQuotes(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if s[0] != '\'' && s[0] != '"' && !strings.HasPrefix(s, "“") {
		first, rest, _ := strings.Cut(s, " ")
		if rest = strings.TrimSpace(rest); rest != "" {
			return []string{first, rest}
		}
		return []string{first}
	}
	end := "\""
	start := 1
	switch {
	case s[0] == '\'':
		end = "'"
	case strings.HasPrefix(s, "“"):
		end, start = "”", len("“")
	}
	i := strings.Index(s[start:], end)
	if i < 0 {
		first, rest, _ := strings.Cut(s, " ")
		return []string{first, strings.TrimSpace(rest)}
	}
	out := []string{s[start : start+i]}
	if rest := strings.TrimSpace(s[start+i+len(end):]); rest != "" {
		out = append(out, rest)
	}
	return out
}

func (a *App) cmdFilter(m *Msg, args string) {
	grp, title, ok := a.groupAdminCheck(m)
	if !ok {
		return
	}
	if args == "" {
		_, _ = a.T.Send(m.ChatID, "Command Incomplete :(", nil, SendOpts{ReplyTo: m.ID})
		return
	}
	ex := splitQuotes(args)
	text := strings.ToLower(ex[0])
	var reply, fileID string
	var kb Keyboard
	var alerts []string
	rep := a.T.Replied(m.ChatID, m.ReplyToID)
	switch {
	case rep == nil && len(ex) < 2:
		_, _ = a.T.Send(m.ChatID, "Add some content to save your filter!", nil, SendOpts{ReplyTo: m.ID})
		return
	case rep == nil:
		reply, kb, alerts = parseButtons(ex[1], text)
		if reply == "" {
			_, _ = a.T.Send(m.ChatID, "You cannot have buttons alone, give some text to go with it!", nil, SendOpts{ReplyTo: m.ID})
			return
		}
	case len(rep.Buttons) > 0:
		kb = rep.Buttons
		if rep.Doc != nil {
			fileID, reply = tgutil.EncodeFileID(rep.Doc.Ref), rep.HTML
		} else {
			reply = rep.HTML
		}
	case rep.Doc != nil:
		fileID = tgutil.EncodeFileID(rep.Doc.Ref)
		reply, kb, alerts = parseButtons(rep.HTML, text)
	case rep.HTML != "":
		reply, kb, alerts = parseButtons(rep.HTML, text)
	default:
		return
	}
	alertStr := "None"
	if len(alerts) > 0 {
		var q []string
		for _, al := range alerts {
			q = append(q, pyQuote(al))
		}
		alertStr = "[" + strings.Join(q, ", ") + "]"
	}
	if fileID == "" {
		fileID = "None"
	}
	db.AddFilter(a.ctx(), grp, text, reply, encodeButtons(kb), fileID, alertStr)
	_, _ = a.T.Send(m.ChatID, "Filter for  <code>"+escape(text)+"</code>  added in  <b>"+escape(title)+"</b>", nil, SendOpts{ReplyTo: m.ID})
}

func (a *App) cmdFilters(m *Msg) {
	if m.UserID == 0 {
		_, _ = a.T.Send(m.ChatID, fmt.Sprintf("You are anonymous admin. Use /connect %d in PM", m.ChatID), nil, SendOpts{ReplyTo: m.ID})
		return
	}
	grp, title, ok := a.targetGroup(m.UserID, m.ChatID, m.Kind, m.ChatTitle)
	if !ok {
		_, _ = a.T.Send(m.ChatID, "I'm not connected to any groups!", nil, SendOpts{ReplyTo: m.ID})
		return
	}
	kws := db.GetFilters(a.ctx(), grp)
	if len(kws) == 0 {
		_, _ = a.T.Send(m.ChatID, "There are no active filters in "+escape(title), nil, SendOpts{ReplyTo: m.ID})
		return
	}
	sort.Strings(kws)
	txt := "Total number of filters in " + escape(title) + " : " + fmt.Sprint(len(kws)) + "\n\n"
	for _, k := range kws {
		txt += " × <code>" + escape(k) + "</code>\n"
	}
	if len(txt) > 4000 {
		txt = txt[:4000]
	}
	_, _ = a.T.Send(m.ChatID, txt, nil, SendOpts{ReplyTo: m.ID})
}

func (a *App) cmdDel(m *Msg, args string) {
	grp, title, ok := a.groupAdminCheck(m)
	if !ok {
		return
	}
	if args == "" {
		_, _ = a.T.Send(m.ChatID, "<i>Mention the filtername which you wanna delete!</i>\n\n<code>/del filtername</code>\n\nUse /viewfilters to view all available filters", nil, SendOpts{ReplyTo: m.ID})
		return
	}
	text := strings.ToLower(args)
	if db.DeleteFilter(a.ctx(), grp, text) {
		_, _ = a.T.Send(m.ChatID, "'<code>"+escape(text)+"</code>' deleted. I'll not respond to that filter anymore.", nil, SendOpts{ReplyTo: m.ID})
	} else {
		_, _ = a.T.Send(m.ChatID, "Couldn't find that filter!", nil, SendOpts{ReplyTo: m.ID})
	}
	_ = title
}

func (a *App) cmdDelAll(m *Msg) {
	grp, title, ok := a.targetGroup(m.UserID, m.ChatID, m.Kind, m.ChatTitle)
	if !ok {
		_, _ = a.T.Send(m.ChatID, "I'm not connected to any groups!", nil, SendOpts{ReplyTo: m.ID})
		return
	}
	if a.T.Role(grp, m.UserID) != "owner" && !a.isAdmin(m.UserID) {
		_, _ = a.T.Send(m.ChatID, "Only group owner can do that!", nil, SendOpts{ReplyTo: m.ID})
		return
	}
	if db.CountFilters(a.ctx(), grp) == 0 {
		_, _ = a.T.Send(m.ChatID, "Nothing to delete in "+escape(title), nil, SendOpts{ReplyTo: m.ID})
		return
	}
	_, _ = a.T.Send(m.ChatID, "Do you want to continue?\nAll filters of <b>"+escape(title)+"</b> will be deleted.",
		Keyboard{Row(CB("YES", "delallconfirm"), CB("CANCEL", "delallcancel"))}, SendOpts{ReplyTo: m.ID})
}
