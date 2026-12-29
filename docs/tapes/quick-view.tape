Source docs/tapes/settings.tape
Output "/tmp/pc-docs-demo/quick-view.webm"

Hide
Type "clear && HOME=$PC_DEMO_HOME XDG_CONFIG_HOME=$PC_DEMO_HOME/.config ./pc $PC_DEMO_HOME/media/photo-tools/scripts $PC_DEMO_HOME/media/trips"
Enter
Wait+Screen /QuitNow/
Sleep 3s
Down 3
Type ":"
Sleep 500ms
Type "V"
# Long enough for the "Quick view on" message to disappear.
Sleep 6s
Show
Sleep 500ms
Screenshot docs/assets/quick-view.png
Sleep 500ms
Hide
Escape
Down 3
Type ":"
Sleep 500ms
Type "V"
Escape
Type ":"
Type "q"
Sleep 500ms
Enter
