Source docs/tapes/settings.tape
Output "/tmp/pc-docs-demo/carousel.webm"

Hide
Type "clear && HOME=$PC_DEMO_HOME XDG_CONFIG_HOME=$PC_DEMO_HOME/.config ./pc $PC_DEMO_HOME/media/game-nights $PC_DEMO_HOME/media/aerial"
Enter
Wait+Screen /QuitNow/
Sleep 3s
Alt+v
Sleep 1s
Down 1
Sleep 6s
Show
Sleep 500ms
Screenshot docs/assets/carousel.png
Sleep 500ms
Hide
Alt+v
Sleep 500ms
Type ":"
Type "q"
Sleep 500ms
Enter
