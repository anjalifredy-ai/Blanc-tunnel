package io.blanc.lan.mixin;

import io.blanc.lan.BlancLanSettings;
import net.minecraft.server.integrated.IntegratedServer;
import org.spongepowered.asm.mixin.Mixin;
import org.spongepowered.asm.mixin.injection.At;
import org.spongepowered.asm.mixin.injection.Inject;
import org.spongepowered.asm.mixin.injection.callback.CallbackInfoReturnable;

@Mixin(IntegratedServer.class)
public abstract class IntegratedServerMixin {
    @Inject(method = "getMaxPlayerCount", at = @At("HEAD"), cancellable = true)
    private void blanc$useConfiguredMaxPlayers(CallbackInfoReturnable<Integer> cir) {
        cir.setReturnValue(BlancLanSettings.maxPlayers);
    }
}
