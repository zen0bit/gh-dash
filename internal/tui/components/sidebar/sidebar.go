package sidebar

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	zone "github.com/lrstanley/bubblezone/v2"

	"github.com/dlvhdr/gh-dash/v4/internal/tui/context"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/keys"
	"github.com/dlvhdr/gh-dash/v4/internal/utils"
)

const (
	ResizeZoneID     = "sidebar-resize"
	MinPreviewWidth  = 30
	MaxPreviewWidth  = 150
	ResizeHandleChar = "│"
	ScrollbarWidth   = 1
	ScrollThumbChar  = "┃"
	ScrollTrackChar  = "│"
)

// ResizeMsg is sent when the sidebar is resized via mouse drag
type ResizeMsg struct {
	NewWidth int
}

// ResizeStartMsg indicates the start of a resize drag operation
type ResizeStartMsg struct{}

// ResizeEndMsg indicates the end of a resize drag operation
type ResizeEndMsg struct{}

type Model struct {
	IsOpen     bool
	data       string
	viewport   viewport.Model
	ctx        *context.ProgramContext
	emptyState string
	isResizing bool
}

func NewModel() Model {
	vp := viewport.New(
		viewport.WithWidth(0),
		viewport.WithHeight(0),
	)

	return Model{
		IsOpen:     false,
		data:       "",
		viewport:   vp,
		ctx:        nil,
		emptyState: "Nothing selected...",
	}
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, keys.Keys.PageDown):
			m.viewport.HalfPageDown()

		case key.Matches(msg, keys.Keys.PageUp):
			m.viewport.HalfPageUp()
		}

	case tea.MouseMsg:
		return m.handleMouseMsg(msg)
	}

	return m, nil
}

func (m Model) handleMouseMsg(msg tea.MouseMsg) (Model, tea.Cmd) {
	if !m.IsOpen || m.ctx == nil {
		return m, nil
	}

	mouse := msg.Mouse()

	// Handle scroll wheel in the sidebar area
	sidebarStartX := m.ctx.ScreenWidth - m.ctx.PreviewWidth
	if m.ctx.PreviewWidth <= 0 {
		sidebarStartX = m.ctx.ScreenWidth - int(m.ctx.Config.Defaults.Preview.Width)
	}
	if mouse.X >= sidebarStartX {
		switch mouse.Button {
		case tea.MouseWheelUp:
			m.viewport.ScrollUp(3)
			return m, nil
		case tea.MouseWheelDown:
			m.viewport.ScrollDown(3)
			return m, nil
		}
	}

	// Handle resize zone interactions
	if zone.Get(ResizeZoneID).InBounds(msg) {
		if _, ok := msg.(tea.MouseClickMsg); ok && mouse.Button == tea.MouseLeft {
			m.isResizing = true
			return m, func() tea.Msg { return ResizeStartMsg{} }
		}
	}

	// Handle drag while resizing
	if m.isResizing {
		switch msg.(type) {
		case tea.MouseMotionMsg:
			// Calculate new width based on mouse position
			// Mouse X is relative to the terminal, sidebar is on the right
			// New width = ScreenWidth - MouseX
			newWidth := m.ctx.ScreenWidth - mouse.X
			if newWidth < MinPreviewWidth {
				newWidth = MinPreviewWidth
			}
			if newWidth > MaxPreviewWidth {
				newWidth = MaxPreviewWidth
			}
			// Don't let the sidebar take more than 70% of the screen
			maxWidth := int(float64(m.ctx.ScreenWidth) * 0.7)
			if newWidth > maxWidth {
				newWidth = maxWidth
			}
			return m, func() tea.Msg { return ResizeMsg{NewWidth: newWidth} }

		case tea.MouseReleaseMsg:
			m.isResizing = false
			return m, func() tea.Msg { return ResizeEndMsg{} }
		}
	}

	return m, nil
}

// IsResizing returns whether a resize operation is in progress
func (m Model) IsResizing() bool {
	return m.isResizing
}

// SetResizing sets the resizing state
func (m *Model) SetResizing(resizing bool) {
	m.isResizing = resizing
}

func (m Model) View() string {
	if !m.IsOpen {
		return ""
	}

	if m.ctx.PreviewPosition == "bottom" {
		height := m.ctx.DynamicPreviewHeight
		width := m.ctx.DynamicPreviewWidth
		style := m.ctx.Styles.Sidebar.BottomRoot.
			Height(height).
			Width(width)

		if m.data == "" {
			return style.Align(lipgloss.Center).Render(
				lipgloss.PlaceVertical(height, lipgloss.Center, m.emptyState),
			)
		}

		return style.Render(lipgloss.JoinVertical(
			lipgloss.Top,
			m.viewport.View(),
			m.ctx.Styles.Sidebar.PagerStyle.
				Render(fmt.Sprintf("%d%%", int(m.viewport.ScrollPercent()*100))),
		))
	}

	// Right mode
	height := m.ctx.MainContentHeight
	width := m.ctx.PreviewWidth
	if width <= 0 {
		width = m.ctx.DynamicPreviewWidth
	}
	if width <= 0 {
		width = int(m.ctx.Config.Defaults.Preview.Width)
	}

	var content string
	if m.data == "" {
		// Content style without the left border and scrollbar
		contentStyle := lipgloss.NewStyle().
			Height(height).
			Width(width - 1) // Subtract 1 for the resize handle
		content = contentStyle.Align(lipgloss.Center).Render(
			lipgloss.PlaceVertical(height, lipgloss.Center, m.emptyState),
		)
	} else {
		// Render scrollbar
		scrollbar := m.renderScrollbar(height - m.ctx.Styles.Sidebar.PagerHeight)

		// Content style - subtract space for resize handle and scrollbar
		contentWidth := width - 1 - ScrollbarWidth

		// Note: Avoid using MaxWidth() on content that may contain zone markers
		// as it can truncate them and cause visual artifacts.
		viewportContent := m.viewport.View()

		pager := lipgloss.NewStyle().
			Width(contentWidth).
			Render(m.ctx.Styles.Sidebar.PagerStyle.
				Render(fmt.Sprintf("%d%%", int(m.viewport.ScrollPercent()*100))))

		mainContent := lipgloss.JoinVertical(lipgloss.Top, viewportContent, pager)

		// Join content and scrollbar
		content = lipgloss.JoinHorizontal(lipgloss.Top, mainContent, scrollbar)
	}

	contentHeight := lipgloss.Height(content)
	if height > contentHeight {
		content = lipgloss.PlaceVertical(height, lipgloss.Top, content)
		contentHeight = lipgloss.Height(content)
	}
	actualHeight := utils.Max(height, contentHeight)
	resizeHandle := m.renderResizeHandle(actualHeight)
	if contentHeight < actualHeight {
		content = lipgloss.PlaceVertical(actualHeight, lipgloss.Top, content)
	}

	// Join the resize handle and content horizontally
	return lipgloss.JoinHorizontal(lipgloss.Top, resizeHandle, content)
}

func (m Model) renderScrollbar(height int) string {
	if height <= 0 {
		return ""
	}

	totalLines := m.viewport.TotalLineCount()
	visibleLines := m.viewport.Height()

	// If all content fits, no scrollbar needed
	if totalLines <= visibleLines {
		return lipgloss.NewStyle().
			Width(ScrollbarWidth).
			Height(height).
			Render("")
	}

	// Calculate thumb size (minimum 1 line)
	thumbSize := max(1, (visibleLines*height)/totalLines)

	// Calculate thumb position
	scrollPercent := m.viewport.ScrollPercent()
	maxThumbPos := height - thumbSize
	thumbPos := int(float64(maxThumbPos) * scrollPercent)

	// Build scrollbar string
	scrollbar := ""
	trackStyle := lipgloss.NewStyle().Foreground(m.ctx.Theme.FaintBorder)
	thumbStyle := lipgloss.NewStyle().Foreground(m.ctx.Theme.PrimaryBorder)

	for i := 0; i < height; i++ {
		if i >= thumbPos && i < thumbPos+thumbSize {
			scrollbar += thumbStyle.Render(ScrollThumbChar)
		} else {
			scrollbar += trackStyle.Render(ScrollTrackChar)
		}
		if i < height-1 {
			scrollbar += "\n"
		}
	}

	return lipgloss.NewStyle().
		Width(ScrollbarWidth).
		Height(height).
		Render(scrollbar)
}

func (m Model) renderResizeHandle(height int) string {
	// Create a vertical line as the resize handle
	handleStyle := lipgloss.NewStyle().
		Foreground(m.ctx.Theme.PrimaryBorder).
		Width(1).
		Height(height)

	// Build the handle string (vertical line)
	handle := ""
	for i := 0; i < height; i++ {
		handle += ResizeHandleChar
		if i < height-1 {
			handle += "\n"
		}
	}

	return zone.Mark(ResizeZoneID, handleStyle.Render(handle))
}

func (m *Model) SetContent(data string) {
	m.data = data
	m.viewport.SetContent(data)
}

func (m *Model) GetSidebarContentWidth() int {
	if m.ctx == nil || m.ctx.Config == nil {
		return 0
	}
	width := m.ctx.PreviewWidth
	if width <= 0 {
		width = m.ctx.DynamicPreviewWidth
	}
	if width <= 0 {
		width = int(m.ctx.Config.Defaults.Preview.Width)
	}
	if m.ctx.PreviewPosition == "bottom" {
		return max(0, width)
	}
	return max(0, width-m.ctx.Styles.Sidebar.BorderWidth)
}

func (m *Model) ScrollToTop() {
	m.viewport.GotoTop()
}

func (m *Model) ScrollToBottom() {
	m.viewport.GotoBottom()
}

func (m *Model) YOffset() int {
	return m.viewport.YOffset()
}

func (m *Model) ScrollToPercent(percent float64) {
	totalLines := m.viewport.TotalLineCount()
	targetLine := int(float64(totalLines) * percent)
	m.viewport.SetYOffset(targetLine)
}

func (m *Model) UpdateProgramContext(ctx *context.ProgramContext) {
	if ctx == nil {
		return
	}
	m.ctx = ctx
	if m.ctx.PreviewPosition == "bottom" {
		m.viewport.SetHeight(m.ctx.DynamicPreviewHeight - m.ctx.Styles.Sidebar.PagerHeight)
	} else {
		m.viewport.SetHeight(m.ctx.MainContentHeight - m.ctx.Styles.Sidebar.PagerHeight)
	}
	m.viewport.SetWidth(m.GetSidebarContentWidth())
}
