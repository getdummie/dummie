// Firefox has no side panel api; its sidebar_action is not in WXT's chrome-derived types.
type FirefoxSidebar = { sidebarAction: { toggle: () => Promise<void> } }

export default defineBackground(() => {
  if (import.meta.env.FIREFOX) {
    browser.action.onClicked.addListener(() => void (browser as unknown as FirefoxSidebar).sidebarAction.toggle())
    return
  }
  void browser.sidePanel.setPanelBehavior({ openPanelOnActionClick: true })
})
