pragma ComponentBehavior: Bound
pragma Singleton

import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: discord
    property string channelName
    property string channelID
    property string guildID
    property list<DiscordUser> members

    Component {
        id: discordUser
        DiscordUser {}
    }

    Process {
        id: duckproc
        running: true
        command: [Quickshell.shellDir + "/duck/duck"]
        stdout: SplitParser {
            onRead: msg => {
                discord.parseJSON(msg);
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

    function parseJSON(str: string) {
        const data = JSON.parse(str);

        channelName = data.channel_name ?? "";
        channelID = data.channel_id ?? "";
        guildID = data.guild_id ?? "";

        const users = [];
        if (data.members && Array.isArray(data.members)) {
            for (let i = 0; i < data.members.length; ++i) {
                const m = data.members[i];
                users.push(discordUser.createObject(discord, {
                    userID: m.id ?? "",
                    username: m.username ?? "",
                    avatar: m.avatar ?? "",
                    globalName: m.global_name ?? "",
                    nickname: m.nick ?? "",
                    talking: m.talking ?? false,
                    status: m.status ?? 0
                }));
            }
        }
        members = users;
    }
}
