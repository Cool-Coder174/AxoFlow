package tui

import (
	"fmt"
	"strings"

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

// renderChatCenter renders the chat transcript and input area.
func (m Model) renderChatCenter(w, h int) string {
	inputH := 3
	transcriptH := h - inputH - 1
	if transcriptH < 4 {
		transcriptH = 4
	}

	transcript := m.renderChatTranscript(w-2, transcriptH)
	input := m.renderChatInput(w - 2)

	content := lipgloss.JoinVertical(lipgloss.Left, transcript, input)
	return chatPanelStyle.Width(w).Height(h).Render(content)
}

// renderChatTranscript renders the scrollable message history.
func (m Model) renderChatTranscript(w, h int) string {
	messages := m.chatEngine.Messages
	if len(messages) == 0 {
		welcome := dimStyle.Render("  No messages yet. Press / to start chatting.")
		return lipgloss.NewStyle().Width(w).Height(h).Render(welcome)
	}

	var lines []string
	for _, msg := range messages {
		var rendered string
		switch msg.Role {
		case "user":
			header := userMsgStyle.Render(" you ")
			body := wrapText(msg.Content, w-4)
			rendered = header + "\n" + indentLines(body, "  ")
		case "assistant":
			header := assistantMsgStyle.Render(" axoflow ")
			body := wrapText(msg.Content, w-4)
			rendered = header + "\n" + indentLines(body, "  ")
		case "system":
			rendered = systemMsgStyle.Render("  ▸ " + msg.Content)
		}
		lines = append(lines, rendered, "")
	}

	// Add streaming buffer if active
	if m.chatStreaming && m.chatStreamBuf != "" {
		header := assistantMsgStyle.Render(" axoflow ") + streamIndicator.Render(" ◐")
		body := wrapText(m.chatStreamBuf, w-4)
		lines = append(lines, header+"\n"+indentLines(body, "  "), "")
	} else if m.chatStreaming {
		lines = append(lines, assistantMsgStyle.Render(" axoflow ")+streamIndicator.Render(" thinking…"), "")
	}

	content := strings.Join(lines, "\n")

	// Scroll to bottom: count total lines and offset
	contentLines := strings.Split(content, "\n")
	if len(contentLines) > h {
		start := len(contentLines) - h
		if start < 0 {
			start = 0
		}
		contentLines = contentLines[start:]
		content = strings.Join(contentLines, "\n")
	}

	return lipgloss.NewStyle().Width(w).Height(h).Render(content)
}

// renderChatInput renders the text input area at the bottom of the chat.
func (m Model) renderChatInput(w int) string {
	if m.mode == ChatInputMode {
		cursor := chatCursorStyle.Render("█")
		if strings.Contains(m.chatInput, "\n") {
			// Multiline: show the last line with cursor
			inputLines := strings.Split(m.chatInput, "\n")
			lineCount := len(inputLines)
			lastLine := inputLines[lineCount-1]
			prefix := fmt.Sprintf(" [%d lines] > ", lineCount)
			return chatInputActiveStyle.Width(w).Render(prefix + lastLine + cursor)
		}
		inputText := m.chatInput + cursor
		if len(m.chatInput) > w-6 {
			inputText = "…" + m.chatInput[len(m.chatInput)-w+7:] + cursor
		}
		return chatInputActiveStyle.Width(w).Render(" > " + inputText)
	}

	if m.mode == WorkspacePickerMode {
		cursor := chatCursorStyle.Render("█")
		inputText := m.wsInput + cursor
		hint := ""
		if len(m.wsCompletions) > 1 {
			hint = dimStyle.Render(fmt.Sprintf("  (%d matches, tab to cycle)", len(m.wsCompletions)))
		}
		return chatInputActiveStyle.Width(w).Render(" ws path: " + inputText + hint)
	}

	if m.mode == PlanGoalMode {
		cursor := chatCursorStyle.Render("█")
		inputText := m.planGoalInput + cursor
		return chatInputActiveStyle.Width(w).Render(" goal: " + inputText)
	}

	return chatInputIdleStyle.Width(w).Render(dimStyle.Render(" press / to chat, a to add workspace"))
}

// wrapText performs simple word wrapping at the given width.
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

func indentLines(s string, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

// renderWorkspacePickerOverlay renders the workspace add dialog inline.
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
