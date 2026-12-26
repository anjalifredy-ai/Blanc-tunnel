package io.blanc.lan;

import net.fabricmc.loader.api.FabricLoader;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Properties;

public final class BlancLanSettings {
    private static final Path FILE = FabricLoader.getInstance().getConfigDir().resolve("blanc-lan.properties");
    private static final String[] REGION_IDS = {"in-mum", "in-hyd", "in-maa", "sg-sin", "ae-dxb"};
    private static final String[] REGION_NAMES = {"Mumbai", "Hyderabad", "Chennai", "Singapore", "Dubai"};

    public static boolean onlineMode = false;
    public static boolean commandsAllowed = false;
    public static int maxPlayers = 8;
    public static String region = "in-mum";

    private BlancLanSettings() {}

    public static void load() {
        if (!Files.exists(FILE)) return;
        Properties properties = new Properties();
        try (InputStream input = Files.newInputStream(FILE)) {
            properties.load(input);
            onlineMode = Boolean.parseBoolean(properties.getProperty("onlineMode", "false"));
            commandsAllowed = Boolean.parseBoolean(properties.getProperty("commandsAllowed", "false"));
            maxPlayers = clamp(parseInt(properties.getProperty("maxPlayers"), 8), 2, 20);
            String savedRegion = properties.getProperty("region", "in-mum");
            if (regionIndex(savedRegion) >= 0) region = savedRegion;
        } catch (IOException ignored) {
            // Defaults remain active if the config cannot be read.
        }
    }

    public static void save() {
        Properties properties = new Properties();
        properties.setProperty("onlineMode", Boolean.toString(onlineMode));
        properties.setProperty("commandsAllowed", Boolean.toString(commandsAllowed));
        properties.setProperty("maxPlayers", Integer.toString(maxPlayers));
        properties.setProperty("region", region);
        try {
            Files.createDirectories(FILE.getParent());
            try (OutputStream output = Files.newOutputStream(FILE)) {
                properties.store(output, "Blanc LAN settings");
            }
        } catch (IOException ignored) {
            // Settings remain active for this session if disk access is unavailable.
        }
    }

    public static String regionName() {
        int index = Math.max(0, regionIndex(region));
        return REGION_NAMES[index];
    }

    public static void nextRegion() {
        int next = (Math.max(0, regionIndex(region)) + 1) % REGION_IDS.length;
        region = REGION_IDS[next];
        save();
    }

    public static void cycleMaxPlayers() {
        int[] values = {2, 4, 6, 8, 10, 12, 16, 20};
        int current = 0;
        for (int i = 0; i < values.length; i++) {
            if (values[i] == maxPlayers) current = i;
        }
        maxPlayers = values[(current + 1) % values.length];
        save();
    }

    private static int regionIndex(String id) {
        for (int i = 0; i < REGION_IDS.length; i++) {
            if (REGION_IDS[i].equalsIgnoreCase(id)) return i;
        }
        return -1;
    }

    private static int parseInt(String value, int fallback) {
        try { return Integer.parseInt(value); }
        catch (NumberFormatException ignored) { return fallback; }
    }

    private static int clamp(int value, int min, int max) {
        return Math.max(min, Math.min(max, value));
    }
}
