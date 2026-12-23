# The demo GIF of the README, a short tour: topics, key search with preview, a record,
# the lag of a consumer group and a schema. Rendered by demo.sh (make demo).
Output docs/demo/demo.gif

Set Shell bash
Set FontSize 16
Set LineHeight 1.2
Set Width 2560
Set Height 1440
Set Padding 24
Set Framerate 30
# Night Owl
Set Theme { "name": "Night Owl", "black": "#011627", "red": "#EF5350", "green": "#22DA6E", "yellow": "#ADDB67", "blue": "#82AAFF", "magenta": "#C792EA", "cyan": "#21C7A8", "white": "#FFFFFF", "brightBlack": "#575656", "brightRed": "#EF5350", "brightGreen": "#22DA6E", "brightYellow": "#FFEB95", "brightBlue": "#82AAFF", "brightMagenta": "#C792EA", "brightCyan": "#7FDBCA", "brightWhite": "#FFFFFF", "background": "#011627", "foreground": "#D6DEEB", "selection": "#1D3B53", "cursor": "#7E57C2" }
Set TypingSpeed 10ms

# start ktea hidden, the title shows before the topics are loaded, wait for one of them
Hide
Type "$KTEA_BIN" Enter
Wait+Screen@30s /dev\.finance\.invoice/

Show
Sleep 1.5s

# narrow the topic list to one match, then search by record key
Type@80ms "/"
Sleep 300ms
Type@80ms "pa"
Wait+Screen@10s /Total Topics:\s+1\//
Sleep 500ms
Enter
Sleep 400ms
Ctrl+F
Wait+Screen@10s /More Options|Key or Value/
Sleep 500ms
Tab
Wait+Screen@10s /Key filter/
Down
Tab
Wait+Screen@10s /Key term/
Type "a"
Sleep 800ms
Enter

# the preview follows the selection in the filtered results
Wait+Screen@30s /Preview · Protobuf/
Wait+Screen@30s /Hide Preview/
Sleep 1s
Down@400ms 3
Sleep 1.5s

# the selected record with its headers
Enter
Sleep 2.5s
Escape
Sleep 800ms
Escape
Sleep 800ms

# the lag of a consumer group
Ctrl+L
Wait+Screen@20s /generator/
Sleep 800ms
Type@80ms "/"
Sleep 300ms
Type@80ms "ge"
Wait+Screen@10s /Total Consumer Groups:\s+1\//
Sleep 500ms
Enter
Sleep 500ms
Enter
Wait+Screen@20s /Total Lag/
Sleep 2.5s
Escape
Sleep 800ms

# a schema in the schema registry
Ctrl+L
Wait+Screen@20s /PaymentProcessed/
Sleep 800ms
Type@80ms "/"
Sleep 300ms
Type@80ms "pa"
Wait+Screen@10s /Total Subjects:\s+1\//
Sleep 500ms
Enter
Sleep 500ms
Enter
Wait+Screen@20s /message PaymentProcessed/
Sleep 3s
