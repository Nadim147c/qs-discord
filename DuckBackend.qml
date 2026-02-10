import Quickshell
import Quickshell.Io
import QtQuick

pragma Singleton

Singleton {
    id: root
    property string lyric: ""

    Process {
        id: duckproc
        running: true
        command: [Quickshell.shellDir + "/duck/duck"]
        stdout: SplitParser {
            onRead: msg => {
                var prse = JSON.parse(msg);
                lyric = JSON.stringify(prse["members"]);
            }
        }
    }

    Timer {
        running: true
        repeat: true
        interval: 5000
        
        onTriggered: {
            if (!duckproc.running) {
                duckproc.running = true;
            } 
        }
    }
}