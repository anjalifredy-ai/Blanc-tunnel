package io.blanc.lan;

import com.mojang.brigadier.Command;
import io.blanc.lan.mixin.PlayerManagerAccessor;
import net.fabricmc.api.ClientModInitializer;
import net.fabricmc.fabric.api.client.command.v2.ClientCommandRegistrationCallback;
import net.fabricmc.fabric.api.client.command.v2.ClientCommandManager;
import net.fabricmc.fabric.api.client.screen.v1.ScreenEvents;
import net.minecraft.client.MinecraftClient;
import net.minecraft.client.gui.screen.GameMenuScreen;
import net.minecraft.client.gui.widget.ButtonWidget;
import net.minecraft.server.PlayerManager;
import net.minecraft.server.integrated.IntegratedServer;
import net.minecraft.text.Text;

import java.io.IOException;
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

        ScreenEvents.AFTER_INIT.register((client, screen, scaledWidth, scaledHeight) -> {
            if (screen instanceof GameMenuScreen && client.getServer() != null) {
                screen.addDrawableChild(ButtonWidget.builder(Text.literal("Blanc LAN"), button ->
                    client.setScreen(new BlancLanScreen(screen)))
                    .dimensions(screen.width / 2 - 100, screen.height - 28, 200, 20)
                    .build());
            }
        });
    }

    public static void openLanWorld() {
        MinecraftClient client = MinecraftClient.getInstance();
        IntegratedServer server = client.getServer();
        if (server == null || client.player == null) {
            postChat("[Blanc] Open a single-player world first.");
            return;
        }

        final int port;
        try {
            port = findAvailablePort();
        } catch (IOException exception) {
            postChat("[Blanc] Could not reserve a LAN port: " + exception.getMessage());
            return;
        }

        server.execute(() -> {
            try {
                PlayerManager manager = server.getPlayerManager();
                ((PlayerManagerAccessor) manager).blanc$setMaxPlayers(BlancLanSettings.maxPlayers);
                manager.setCheatsAllowed(BlancLanSettings.commandsAllowed);
                server.setOnlineMode(BlancLanSettings.onlineMode);

                boolean opened = server.openToLan(server.getDefaultGameMode(),
                    BlancLanSettings.commandsAllowed, port);

                client.execute(() -> {
                    if (opened) {
                        String localIp = findLocalIPv4();
                        lastLanAddress = localIp == null ? "" : localIp + ":" + port;
                        postChat("[Blanc] LAN STARTED — " +
                            (lastLanAddress.isEmpty() ? "IP not detected; port " + port : lastLanAddress));
                        postChat("[Blanc] Copy address: open Pause Menu > Blanc LAN > Copy LAN IP.");
                        postChat("[Blanc] Players: " + BlancLanSettings.maxPlayers +
                            " | Online Mode: " + (BlancLanSettings.onlineMode ? "ON" : "OFF") +
                            " | Commands: " + (BlancLanSettings.commandsAllowed ? "ON" : "OFF"));
                        postChat("[Blanc] Selected relay: " + BlancLanSettings.regionName() +
                            " (" + BlancLanSettings.region + "). Start blanc-agent with -lan-discover -region " +
                            BlancLanSettings.region + ".");
                    } else {
                        postChat("[Blanc] Could not open this world to LAN. It may already be open.");
                    }
                });
            } catch (RuntimeException exception) {
                client.execute(() -> postChat("[Blanc] LAN setup failed: " + exception.getMessage()));
            }
        });
    }

    public static void copyLanAddress() {
        MinecraftClient client = MinecraftClient.getInstance();
        if (lastLanAddress.isBlank()) {
            postChat("[Blanc] LAN IP is not available yet. Start LAN first.");
            return;
        }
        client.keyboard.setClipboard(lastLanAddress);
        postChat("[Blanc] Copied LAN address: " + lastLanAddress);
    }

    private static int showStatus() {
        MinecraftClient client = MinecraftClient.getInstance();
        IntegratedServer server = client.getServer();
        String status = server == null
            ? "No single-player world is open."
            : "World is open. Use Pause Menu > Blanc LAN or /blanc lan.";
        postChat("[Blanc] " + status);
        return Command.SINGLE_SUCCESS;
    }

    private static void postChat(String message) {
        MinecraftClient client = MinecraftClient.getInstance();
        if (client.inGameHud != null) {
            client.inGameHud.getChatHud().addMessage(Text.literal(message));
        }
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
                        if (network.getName().toLowerCase().contains("wlan")
                            || network.getName().toLowerCase().contains("wifi")) {
                            return value;
                        }
                        addresses.add(value);
                    }
                }
            }
            return addresses.isEmpty() ? null : addresses.get(0);
        } catch (Exception ignored) {
            return null;
        }
    }
}
