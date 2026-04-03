package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/chat"
	"github.com/charmbracelet/lipgloss"
)

// renderChatView renders the main chat-first layout with optional sidebars.
func (m Model) renderChatView(w int) string {
	ld := computeLayout(w, m.height)
	center := m.renderChatCenter(ld.centerW, ld.contentH)

	if !ld.showLeft && !ld.showRight {
		return center
	}

	var parts []string
	if ld.showLeft {
		parts = append(parts, m.renderSidebarLeft(ld.leftW, ld.contentH))
	}
	parts = append(parts, center)
	if ld.showRight {
		parts = append(parts, m.renderSidebarRight(ld.rightW, ld.contentH))
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

// renderChatCenter renders the transcript and input inside the panel border.
func (m Model) renderChatCenter(w, h int) string {
	// Compute dynamic input height based on current content.
	// chatInputActiveStyle has a top border (+1) and 1 content line minimum.
	inputLineCount := len(strings.Split(m.chatInput, "\n"))
	inputH := inputLineCount + 1 // +1 for the top border
	if inputH < 2 {
		inputH = 2
	}
	if inputH > 6 {
		inputH = 6 // cap multiline preview
	}

	// Inner height = panel height minus border (2 rows).
	innerH := h - 2
	if innerH < 6 {
		innerH = 6
	}

	// 1 blank separator row between transcript and input.
	transcriptH := innerH - inputH - 1
	if transcriptH < 3 {
		transcriptH = 3
	}

	// Inner content width = panel width minus border (2 cols).
	innerW := w - 2
	if innerW < 10 {
		innerW = 10
	}

	transcript := m.renderChatTranscript(innerW, transcriptH)
	sep := lipgloss.NewStyle().Width(innerW).Render("") // blank separator row
	input := m.renderChatInput(innerW)

	content := lipgloss.JoinVertical(lipgloss.Left, transcript, sep, input)

	border := chatPanelStyle
	if m.mode == ChatInputMode {
		border = chatPanelActiveStyle
	}
	return border.Width(w).Height(h).Render(content)
}

// renderChatTranscript renders the scrollable message history.
func (m Model) renderChatTranscript(w, h int) string {
	messages := m.chatEngine.Messages

	if len(messages) == 0 && !m.chatStreaming {
		return m.renderEmptyChat(w, h)
	}

	// Pre-render every message into individual lines.
	var allLines []string
	for _, msg := range messages {
		block := m.renderMessageBlock(msg, w)
		allLines = append(allLines, splitLines(block)...)
	}

	// Append the active streaming block at the bottom.
	if m.chatStreaming {
		block := m.renderStreamingBlock(w)
		allLines = append(allLines, splitLines(block)...)
	}

	total := len(allLines)

	// Scroll offset: 0 = stick to bottom, N = N lines scrolled up.
	offset := m.chatScrollOffset
	maxOffset := total - h
	if maxOffset < 0 {
		maxOffset = 0
	}
	if offset > maxOffset {
		offset = maxOffset
	}
	if offset < 0 {
		offset = 0
	}

	end := total - offset
	start := end - h
	if start < 0 {
		start = 0
	}
	if end > total {
		end = total
	}

	visible := allLines[start:end]

	// Pad the top with empty rows so content stays anchored to the bottom
	// when there are fewer lines than the viewport.
	result := make([]string, h)
	pad := h - len(visible)
	if pad < 0 {
		pad = 0
	}
	copy(result[pad:], visible)

	// Replace the first row with a scroll hint when the user has scrolled up.
	if offset > 0 {
		result[0] = scrollHintStyle.Render(
			fmt.Sprintf("  ↑ %d line(s) above  (↓ / j to scroll down)", offset),
		)
	}

	return lipgloss.NewStyle().Width(w).Height(h).Render(strings.Join(result, "\n"))
}

// renderMessageBlock renders a single ChatMessage as a multi-line text block.
func (m Model) renderMessageBlock(msg chat.ChatMessage, w int) string {
	switch msg.Role {
	case "user":
		ts := formatMsgTimestamp(msg.Timestamp)
		header := buildUserHeader(w, ts)
		body := indentLines(wrapText(msg.Content, w-2), "  ")
		return header + "\n" + body + "\n"

	case "assistant":
		ts := formatMsgTimestamp(msg.Timestamp)
		header := buildAssistantHeader(w, ts)
		body := indentLines(wrapText(msg.Content, w-2), "  ")
		return header + "\n" + body + "\n"

	case "system":
		return buildSystemNotice(msg.Content, w) + "\n"
	}
	return ""
}

// renderStreamingBlock renders the in-progress assistant response.
func (m Model) renderStreamingBlock(w int) string {
	indicator := streamIndicator.Render("◐")
	label := assistantMsgStyle.Render(" axoflow ")
	tsStr := msgTimestampStyle.Render("  now")

	lw := lipgloss.Width(label) + lipgloss.Width(indicator) + 1
	tsW := lipgloss.Width(tsStr)
	ruleW := w - lw - tsW - 2
	if ruleW < 1 {
		ruleW = 1
	}
	rule := msgRuleStyle.Render(strings.Repeat("─", ruleW))
	header := label + indicator + " " + rule + tsStr

	var body string
	if m.chatStreamBuf != "" {
		body = indentLines(wrapText(m.chatStreamBuf, w-2), "  ")
		body += chatCursorStyle.Render("▌")
	} else {
		body = "  " + dimStyle.Render("thinking…")
	}

	return header + "\n" + body + "\n"
}

// renderEmptyChat renders a calm, inviting empty state centered in the viewport.
func (m Model) renderEmptyChat(w, h int) string {
	centeredLine := func(text string, style lipgloss.Style) string {
		rendered := style.Render(text)
		pad := (w - lipgloss.Width(rendered)) / 2
		if pad < 0 {
			pad = 0
		}
		return strings.Repeat(" ", pad) + rendered
	}

	lines := []string{
		centeredLine("◈  AxoFlow", emptyChatTitleStyle),
		"",
		centeredLine("Ask me anything about your codebase.", emptyChatHintStyle),
		centeredLine("I can scan, plan, explain architecture,", emptyChatHintStyle),
		centeredLine("and help you navigate your workspace.", emptyChatHintStyle),
		"",
		centeredLine(strings.Repeat("─", 30), dimStyle),
		"",
		centeredLine("Press  /  to start chatting", dimStyle),
	}

	topPad := (h - len(lines)) / 2
	if topPad < 0 {
		topPad = 0
	}

	var result []string
	for i := 0; i < topPad; i++ {
		result = append(result, "")
	}
	result = append(result, lines...)

	return lipgloss.NewStyle().Width(w).Height(h).Render(strings.Join(result, "\n"))
}

// renderChatInput renders the composer area anchored at the bottom.
func (m Model) renderChatInput(w int) string {
	switch m.mode {
	case ChatInputMode:
		return m.renderActiveChatInput(w)
	case WorkspacePickerMode:
		return m.renderWorkspaceInput(w)
	case PlanGoalMode:
		return m.renderPlanGoalInput(w)
	default:
		hint := dimStyle.Render("  press / to chat  ·  a to add workspace  ·  ? for help")
		return chatInputIdleStyle.Width(w).Render(hint)
	}
}

func (m Model) renderActiveChatInput(w int) string {
	cursor := chatCursorStyle.Render("█")

	if strings.Contains(m.chatInput, "\n") {
		lines := strings.Split(m.chatInput, "\n")
		lineCount := len(lines)
		lastLine := lines[lineCount-1]
		countTag := dimStyle.Render(fmt.Sprintf("[%d lines] ", lineCount))
		maxLineW := w - lipgloss.Width(countTag) - 4
		visible := lastLine
		if maxLineW > 0 {
			runes := []rune(visible)
			if lipgloss.Width(visible) > maxLineW {
				visible = string(runes[len(runes)-maxLineW:])
			}
		}
		return chatInputActiveStyle.Width(w).Render(countTag + visible + cursor)
	}

	inputText := m.chatInput
	maxInputW := w - 6
	if maxInputW > 0 {
		runes := []rune(inputText)
		if lipgloss.Width(inputText) > maxInputW {
			inputText = "…" + string(runes[len(runes)-maxInputW+1:])
		}
	}
	return chatInputActiveStyle.Width(w).Render("  > " + inputText + cursor)
}

func (m Model) renderWorkspaceInput(w int) string {
	cursor := chatCursorStyle.Render("█")
	hint := ""
	if len(m.wsCompletions) > 1 {
		hint = dimStyle.Render(fmt.Sprintf("  (%d matches, tab to cycle)", len(m.wsCompletions)))
	}
	return chatInputActiveStyle.Width(w).Render("  ws path: " + m.wsInput + cursor + hint)
}

func (m Model) renderPlanGoalInput(w int) string {
	cursor := chatCursorStyle.Render("█")
	return chatInputActiveStyle.Width(w).Render("  goal: " + m.planGoalInput + cursor)
}

// --- Header / notice helper functions ---

// buildUserHeader produces a right-aligned header for user messages.
// Layout: ────────────────────────────── ▸ you  HH:MM
func buildUserHeader(w int, ts string) string {
	label := userMsgStyle.Render(" you ")
	tsStr := msgTimestampStyle.Render("  " + ts)
	lw := lipgloss.Width(label)
	tsW := lipgloss.Width(tsStr)
	ruleW := w - lw - tsW - 2
	if ruleW < 1 {
		ruleW = 1
	}
	rule := msgRuleStyle.Render(strings.Repeat("─", ruleW))
	return rule + " " + label + tsStr
}

// buildAssistantHeader produces a left-aligned header for assistant messages.
// Layout: ◈ axoflow ──────────────────────────────  HH:MM
func buildAssistantHeader(w int, ts string) string {
	label := assistantMsgStyle.Render(" axoflow ")
	tsStr := msgTimestampStyle.Render("  " + ts)
	lw := lipgloss.Width(label)
	tsW := lipgloss.Width(tsStr)
	ruleW := w - lw - tsW - 2
	if ruleW < 1 {
		ruleW = 1
	}
	rule := msgRuleStyle.Render(strings.Repeat("─", ruleW))
	return label + " " + rule + tsStr
}

// buildSystemNotice produces a subtle inline separator for system events.
// Layout: ── notice text ──────────────────────────
func buildSystemNotice(content string, w int) string {
	prefix := "── "
	text := truncate(content, w-8)
	textW := lipgloss.Width(text)
	suffixLen := w - len(prefix) - textW - 1
	if suffixLen < 2 {
		suffixLen = 2
	}
	line := prefix + text + " " + strings.Repeat("─", suffixLen)
	return systemMsgStyle.Render(line)
}

// --- Utility functions ---

// splitLines splits a rendered block into individual lines, dropping the
// trailing empty string that strings.Split produces from a trailing "\n".
func splitLines(s string) []string {
	if s == "" {
		return []string{""}
	}
	lines := strings.Split(s, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// wrapText performs word-aware line wrapping at the given width.
func wrapText(s string, width int) string {
	if width <= 0 {
		return s
	}
	var result strings.Builder
	for _, line := range strings.Split(s, "\n") {
		if lipgloss.Width(line) <= width {
			result.WriteString(line + "\n")
			continue
		}
		words := strings.Fields(line)
		currentLine := ""
		for _, word := range words {
			test := currentLine
			if test != "" {
				test += " "
			}
			test += word
			if lipgloss.Width(test) > width && currentLine != "" {
				result.WriteString(currentLine + "\n")
				currentLine = word
			} else {
				currentLine = test
			}
		}
		if currentLine != "" {
			result.WriteString(currentLine + "\n")
		}
	}
	return strings.TrimRight(result.String(), "\n")
}

// indentLines prepends prefix to every line in s.
func indentLines(s string, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

// formatMsgTimestamp formats a message timestamp compactly.
// Same-day messages show HH:MM; older messages show "Jan 02 HH:MM".
func formatMsgTimestamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	return t.Format("Jan 02 15:04")
}

// renderWorkspacePickerOverlay renders the workspace-add dialog as an overlay.
func (m Model) renderWorkspacePickerOverlay(w int) string {
	var b strings.Builder
	b.WriteString(labelStyle.Render("⟡ Add Workspace Path") + "\n\n")
	b.WriteString("  Enter the absolute or relative path to a workspace directory.\n")
	b.WriteString("  The path will be validated before adding.\n\n")

	cursor := chatCursorStyle.Render("█")
	b.WriteString(fmt.Sprintf("  Path: %s%s\n", valueStyle.Render(m.wsInput), cursor))

	if m.wsInputError != "" {
		b.WriteString("\n  " + statusErr.Render("✕ "+m.wsInputError) + "\n")
	}

	if len(m.wsCompletions) > 0 {
		b.WriteString("\n" + sectionTitle.Render("  Completions") + "\n")
		limit := 8
		if len(m.wsCompletions) < limit {
			limit = len(m.wsCompletions)
		}
		for i := 0; i < limit; i++ {
			prefix := "  "
			if i == m.wsCompletionIdx {
				prefix = selectedStyle.Render("▸ ")
			}
			b.WriteString(prefix + dimStyle.Render(m.wsCompletions[i]) + "\n")
		}
		if len(m.wsCompletions) > limit {
			b.WriteString(dimStyle.Render(fmt.Sprintf("  … and %d more", len(m.wsCompletions)-limit)) + "\n")
		}
	}

	b.WriteString("\n" + dimStyle.Render("  enter:confirm  tab:complete  esc:cancel"))
	return panelStyle.Width(w - 2).Render(b.String())
}
