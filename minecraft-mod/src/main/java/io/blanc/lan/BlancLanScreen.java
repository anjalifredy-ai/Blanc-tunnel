package io.blanc.lan;

import net.minecraft.client.MinecraftClient;
import net.minecraft.client.gui.DrawContext;
import net.minecraft.client.gui.screen.Screen;
import net.minecraft.client.gui.widget.ButtonWidget;
import net.minecraft.text.Text;

public final class BlancLanScreen extends Screen {
    private final Screen parent;
    private ButtonWidget onlineButton;
    private ButtonWidget playersButton;
    private ButtonWidget regionButton;
    private ButtonWidget commandsButton;

    public BlancLanScreen(Screen parent) {
        super(Text.literal("Blanc LAN"));
        this.parent = parent;
    }

    @Override
    protected void init() {
        int center = this.width / 2;
        int buttonWidth = Math.min(230, this.width - 24);
        int left = center - buttonWidth / 2;
        int y = Math.max(42, this.height / 2 - 82);
        int gap = 23;

        onlineButton = addDrawableChild(ButtonWidget.builder(onlineLabel(), button -> {
            BlancLanSettings.onlineMode = !BlancLanSettings.onlineMode;
            BlancLanSettings.save();
            onlineButton.setMessage(onlineLabel());
        }).dimensions(left, y, buttonWidth, 20).build());

        playersButton = addDrawableChild(ButtonWidget.builder(playersLabel(), button -> {
            BlancLanSettings.cycleMaxPlayers();
            playersButton.setMessage(playersLabel());
        }).dimensions(left, y += gap, buttonWidth, 20).build());

        regionButton = addDrawableChild(ButtonWidget.builder(regionLabel(), button -> {
            BlancLanSettings.nextRegion();
            regionButton.setMessage(regionLabel());
        }).dimensions(left, y += gap, buttonWidth, 20).build());

        commandsButton = addDrawableChild(ButtonWidget.builder(commandsLabel(), button -> {
            BlancLanSettings.commandsAllowed = !BlancLanSettings.commandsAllowed;
            BlancLanSettings.save();
            commandsButton.setMessage(commandsLabel());
        }).dimensions(left, y += gap, buttonWidth, 20).build());

        addDrawableChild(ButtonWidget.builder(Text.literal("Start / Open LAN"), button -> {
            BlancLanClient.openLanWorld();
        }).dimensions(left, y += gap, buttonWidth, 20).build());

        addDrawableChild(ButtonWidget.builder(Text.literal("Copy LAN IP"), button -> {
            BlancLanClient.copyLanAddress();
        }).dimensions(left, y += gap, buttonWidth, 20).build());

        addDrawableChild(ButtonWidget.builder(Text.literal("Done"), button -> close())
            .dimensions(left, y += gap, buttonWidth, 20).build());
    }

    @Override
    public void render(DrawContext context, int mouseX, int mouseY, float delta) {
        renderBackground(context, mouseX, mouseY, delta);
        context.drawCenteredTextWithShadow(textRenderer, Text.literal("BLANC LAN"), width / 2, 18, 0xFFFFFF);
        context.drawCenteredTextWithShadow(textRenderer,
            Text.literal("LAN hosting • tunnel region • connection settings"),
            width / 2, 30, 0xA8B8D8);
        super.render(context, mouseX, mouseY, delta);
    }

    @Override
    public void close() {
        MinecraftClient.getInstance().setScreen(parent);
    }

    private static Text onlineLabel() {
        return Text.literal("Online Mode: " + (BlancLanSettings.onlineMode ? "ON" : "OFF"));
    }

    private static Text playersLabel() {
        return Text.literal("Max Players: " + BlancLanSettings.maxPlayers);
    }

    private static Text regionLabel() {
        return Text.literal("Relay Region: " + BlancLanSettings.regionName());
    }

    private static Text commandsLabel() {
        return Text.literal("Allow Commands: " + (BlancLanSettings.commandsAllowed ? "ON" : "OFF"));
    }
}
