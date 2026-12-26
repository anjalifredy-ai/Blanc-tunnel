package io.blanc.lan;

import com.mojang.brigadier.Command;
import net.fabricmc.api.ClientModInitializer;
import net.fabricmc.fabric.api.client.command.v2.ClientCommandRegistrationCallback;
import net.fabricmc.fabric.api.client.command.v2.ClientCommandManager;
import net.fabricmc.fabric.api.client.screen.v1.ScreenEvents;
import net.fabricmc.fabric.api.client.screen.v1.Screens;
import net.minecraft.client.MinecraftClient;
import net.minecraft.client.gui.screen.GameMenuScreen;
import net.minecraft.client.gui.widget.ButtonWidget;
import net.minecraft.server.PlayerManager;
import net.minecraft.server.integrated.IntegratedServer;
import net.minecraft.text.Text;

import java.io.IOException;
import java.net.DatagramSocket;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.NetworkInterface;
import java.net.ServerSocket;
import java.util.ArrayList;
import java.util.Enumeration;
import java.util.List;

public final class BlancLanClient implements ClientModInitializer {
    private static volatile String lastLanAddress = "";

    @Override
    public void onInitializeClient() {
        BlancLanSettings.load();

        ClientCommandRegistrationCallback.EVENT.register((dispatcher, registryAccess) ->
            dispatcher.register(ClientCommandManager.literal("blanc")
                .then(ClientCommandManager.literal("lan")
                    .executes(context -> {
                        openLanWorld();
                        return Command.SINGLE_SUCCESS;
                    }))
                .then(ClientCommandManager.literal("status")
                    .executes(context -> showStatus()))));

        // Do not gate the button on getServer(): on some client startup/timing
        // paths it is null while the pause screen is being initialized.
        ScreenEvents.AFTER_INIT.register((client, screen, scaledWidth, scaledHeight) -> {
            if (screen instanceof GameMenuScreen && client.world != null) {
                int buttonWidth = Math.min(120, Math.max(80, screen.width - 16));
                int x = screen.width - buttonWidth - 8;
                Screens.getButtons(screen).add(ButtonWidget.builder(Text.literal("Blanc LAN"), button ->
                    client.setScreen(new BlancLanScreen(screen)))
                    .dimensions(x, 8, buttonWidth, 20)
                    .build());
            }
        });
    }

    public static void openLanWorld() {
        MinecraftClient client = MinecraftClient.getInstance();
        IntegratedServer server = client.getServer();
        if (server == null || client.player == null) {
            postChat("[Blanc LAN] Open a single-player world first.");
            return;
        }

        final int port;
        try {
            port = findAvailablePort();
        } catch (IOException exception) {
            postChat("[Blanc LAN] Could not get a LAN port: " + exception.getMessage());
            return;
        }

        server.execute(() -> {
            try {
                PlayerManager manager = server.getPlayerManager();
                manager.setCheatsAllowed(BlancLanSettings.commandsAllowed);
                server.setOnlineMode(BlancLanSettings.onlineMode);

                boolean opened = server.openToLan(server.getDefaultGameMode(),
                    BlancLanSettings.commandsAllowed, port);

                client.execute(() -> {
                    if (opened) {
                        String localIp = findLocalIPv4();
                        lastLanAddress = localIp == null ? "" : localIp + ":" + port;
                        postChat("========== BLANC LAN ==========");
                        postChat(lastLanAddress.isEmpty()
                            ? "[Blanc LAN] LAN started on port " + port + " — local IP could not be detected."
                            : "[Blanc LAN] JOIN ADDRESS: " + lastLanAddress);
                        postChat("[Blanc LAN] Copy address: Pause Menu > Blanc LAN > Copy LAN IP.");
                        postChat("[Blanc LAN] Players: " + BlancLanSettings.maxPlayers
                            + " | Online Mode: " + (BlancLanSettings.onlineMode ? "ON" : "OFF")
                            + " | Commands: " + (BlancLanSettings.commandsAllowed ? "ON" : "OFF"));
                        postChat("[Blanc LAN] Region preference: " + BlancLanSettings.regionName()
                            + ". Agent flag: -lan-discover -region " + BlancLanSettings.region);
                        postChat("[Blanc LAN] Public domain: not configured. This address works on the same Wi-Fi/LAN.");
                        postChat("===============================");
                    } else {
                        postChat("[Blanc LAN] Could not open this world to LAN. It may already be open.");
                    }
                });
            } catch (RuntimeException exception) {
                client.execute(() -> postChat("[Blanc LAN] Setup failed: " + exception.getMessage()));
            }
        });
    }

    public static void copyLanAddress() {
        MinecraftClient client = MinecraftClient.getInstance();
        if (lastLanAddress.isBlank()) {
            postChat("[Blanc LAN] No LAN address yet. Press Start / Open LAN first.");
            return;
        }
        client.keyboard.setClipboard(lastLanAddress);
        postChat("[Blanc LAN] Copied: " + lastLanAddress);
    }

    private static int showStatus() {
        IntegratedServer server = MinecraftClient.getInstance().getServer();
        postChat(server == null
            ? "[Blanc LAN] No single-player world is open."
            : "[Blanc LAN] World is open. Use Pause Menu > Blanc LAN or /blanc lan."
                + (lastLanAddress.isBlank() ? "" : " Address: " + lastLanAddress));
        return Command.SINGLE_SUCCESS;
    }

    private static void postChat(String message) {
        MinecraftClient client = MinecraftClient.getInstance();
        client.execute(() -> {
            if (client.inGameHud != null) {
                client.inGameHud.getChatHud().addMessage(Text.literal(message));
            }
        });
    }

    private static int findAvailablePort() throws IOException {
        try (ServerSocket socket = new ServerSocket(0)) {
            socket.setReuseAddress(false);
            return socket.getLocalPort();
        }
    }

    private static String findLocalIPv4() {
        try {
            Enumeration<NetworkInterface> interfaces = NetworkInterface.getNetworkInterfaces();
            List<String> addresses = new ArrayList<>();
            while (interfaces != null && interfaces.hasMoreElements()) {
                NetworkInterface network = interfaces.nextElement();
                if (!network.isUp() || network.isLoopback()) continue;
                Enumeration<InetAddress> inetAddresses = network.getInetAddresses();
                while (inetAddresses.hasMoreElements()) {
                    InetAddress address = inetAddresses.nextElement();
                    if (address instanceof Inet4Address && address.isSiteLocalAddress()
                        && !address.isLoopbackAddress()) {
                        String value = address.getHostAddress();
                        String name = network.getName().toLowerCase();
                        if (name.contains("wlan") || name.contains("wifi") || name.contains("ap")) {
                            return value;
                        }
                        addresses.add(value);
                    }
                }
            }
            if (!addresses.isEmpty()) return addresses.get(0);
        } catch (Exception ignored) {
            // Try the active default route below.
        }

        // Android devices may expose the Wi-Fi interface under a vendor name.
        try (DatagramSocket socket = new DatagramSocket()) {
            socket.connect(InetAddress.getByName("1.1.1.1"), 53);
            InetAddress local = socket.getLocalAddress();
            if (local instanceof Inet4Address && local.isSiteLocalAddress()
                && !local.isLoopbackAddress()) {
                return local.getHostAddress();
            }
        } catch (Exception ignored) {
            // Report that the local address could not be detected.
        }
        return null;
    }
}