package io.blanc.lan;

import com.mojang.brigadier.Command;
import net.fabricmc.api.ClientModInitializer;
import net.fabricmc.fabric.api.client.command.v2.ClientCommandRegistrationCallback;
import net.fabricmc.fabric.api.client.command.v2.ClientCommandManager;
import net.minecraft.client.MinecraftClient;
import net.minecraft.server.integrated.IntegratedServer;
import net.minecraft.text.Text;

import java.io.IOException;
import java.net.ServerSocket;
import java.util.concurrent.ThreadLocalRandom;

public final class BlancLanClient implements ClientModInitializer {
    @Override
    public void onInitializeClient() {
        ClientCommandRegistrationCallback.EVENT.register((dispatcher, registryAccess) ->
            dispatcher.register(ClientCommandManager.literal("blanc")
                .then(ClientCommandManager.literal("lan")
                    .executes(context -> openLanWorld()))
                .then(ClientCommandManager.literal("status")
                    .executes(context -> showStatus()))));
    }

    private static int openLanWorld() {
        MinecraftClient client = MinecraftClient.getInstance();
        IntegratedServer server = client.getServer();
        if (server == null || client.player == null) {
            client.inGameHud.getChatHud().addMessage(Text.literal("[Blanc] Open a single-player world first."));
            return 0;
        }

        int port;
        try {
            port = findAvailablePort();
        } catch (IOException exception) {
            client.inGameHud.getChatHud().addMessage(Text.literal("[Blanc] Could not reserve a LAN port: " + exception.getMessage()));
            return 0;
        }

        server.execute(() -> {
            boolean opened = server.openToLan(server.getDefaultGameMode(), false, port);
            client.execute(() -> {
                if (opened) {
                    client.inGameHud.getChatHud().addMessage(Text.literal("[Blanc] LAN world opened on TCP port " + port + ". Start blanc-agent with -lan-discover."));
                    client.inGameHud.getChatHud().addMessage(Text.literal("[Blanc] Friends join through your configured Blanc relay hostname."));
                } else {
                    client.inGameHud.getChatHud().addMessage(Text.literal("[Blanc] Could not open this world to LAN."));
                }
            });
        });
        return Command.SINGLE_SUCCESS;
    }

    private static int showStatus() {
        MinecraftClient client = MinecraftClient.getInstance();
        IntegratedServer server = client.getServer();
        String status = server == null ? "No single-player world is open." : "World is open. Use /blanc lan to publish it to LAN.";
        client.inGameHud.getChatHud().addMessage(Text.literal("[Blanc] " + status));
        return Command.SINGLE_SUCCESS;
    }

    private static int findAvailablePort() throws IOException {
        try (ServerSocket socket = new ServerSocket(0)) {
            socket.setReuseAddress(false);
            return socket.getLocalPort();
        }
    }
}
