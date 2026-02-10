import Quickshell
import QtQuick
import Qt5Compat.GraphicalEffects
import Quickshell.Wayland

PanelWindow {
    property bool overlayInteract: false

    WlrLayershell.layer: WlrLayer.Overlay

    anchors {
        top: true
        left: true
        bottom: true
        right: true
    }
    exclusiveZone: 0
    color: overlayInteract ? "#19000000" : "transparent"

    Column {
        id: vcList
        height: childrenRect.height
        width: childrenRect.width
        x: 10
        y: 10
        spacing: 5
        opacity: 1

        Repeater {
            model: JSON.parse(DuckBackend.lyric)

            delegate: Item {
                required property var modelData
                width: childrenRect.width
                height: 48

                Rectangle {
                    color: modelData.talking ? "#57F287" : "transparent"
                    anchors.centerIn: pfpImg
                    width: pfpImg.width + 4
                    height: pfpImg.height + 4
                    radius: width
                }
                Image {
                    width: 48
                    height: 48
                    id: pfpImg
                    cache: true
                    source: "https://cdn.discordapp.com/avatars/" + modelData.id + "/" + modelData.avatar
                    layer.enabled: true
                    layer.effect: OpacityMask {
                        maskSource: Item {
                            width: pfpImg.width
                            height: pfpImg.height
                            Rectangle {
                                anchors.centerIn: parent
                                width: pfpImg.adapt ? pfpImg.width : Math.min(pfpImg.width, pfpImg.height)
                                height: pfpImg.adapt ? pfpImg.height : width
                                radius: Math.min(width, height)
                            }
                        }
                    }

                }

                Rectangle {
                    id: nameBound
                    color: "#99111111"
                    width: nameMetric.tightBoundingRect.width + 12
                    height: nameMetric.tightBoundingRect.height + 10
                    radius: 10
                    anchors.centerIn: nameText
                }

                Text {
                    id: nameText
                    anchors.left: pfpImg.right
                    anchors.leftMargin: 15
                    anchors.verticalCenter: parent.verticalCenter

                    text: modelData.nick
                    color: {
                        switch (modelData.status) {
                            case 0: //unmuted
                                return "white";
                            case 1: // muted
                                return "#aaa";
                            case 2: // deafen
                                return "#ff9999";
                        }
                    }
                    font.pixelSize: 14
                    font.bold: true
                    font.family: "Ubuntu"
                }
                TextMetrics {
                    id: nameMetric
                    font: nameText.font
                    text: nameText.text
                }
            }
        }
    }

    MouseArea {
        anchors.fill: parent

        onClicked: overlayInteract = false;
    }

    MouseArea {
        // for voice list
        anchors.fill: vcList
        drag.target: vcList
    }

    mask: Region{}
}
