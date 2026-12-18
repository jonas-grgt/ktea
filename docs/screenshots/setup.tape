# Shared settings of the README screenshots, see screenshots.sh.
Set Shell bash
Set FontSize 15
Set LineHeight 1.25
Set Width 1792
Set Height 1025
Set Padding 16
# Night Owl, the dark blue of the previous screenshots
Set Theme { "name": "Night Owl", "black": "#011627", "red": "#EF5350", "green": "#22DA6E", "yellow": "#ADDB67", "blue": "#82AAFF", "magenta": "#C792EA", "cyan": "#21C7A8", "white": "#FFFFFF", "brightBlack": "#575656", "brightRed": "#EF5350", "brightGreen": "#22DA6E", "brightYellow": "#FFEB95", "brightBlue": "#82AAFF", "brightMagenta": "#C792EA", "brightCyan": "#7FDBCA", "brightWhite": "#FFFFFF", "background": "#011627", "foreground": "#D6DEEB", "selection": "#1D3B53", "cursor": "#7E57C2" }
Set TypingSpeed 10ms

Hide
Type "$KTEA_BIN" Enter
# the title shows before the topics are loaded, wait for one of them
Wait+Screen@30s /dev\.finance\.invoice/
