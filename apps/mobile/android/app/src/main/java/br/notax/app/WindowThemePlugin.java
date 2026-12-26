package br.notax.app;

import android.graphics.Color;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.CapacitorPlugin;

/**
 * Pinta o fundo da janela com a cor do tema. Em versões do WebView que não
 * desenham sob as barras do sistema, é ele que aparece atrás delas.
 */
@CapacitorPlugin(name = "WindowTheme")
public class WindowThemePlugin extends Plugin {

    @PluginMethod
    public void setBackground(PluginCall call) {
        int color;
        try {
            color = Color.parseColor(call.getString("color", ""));
        } catch (IllegalArgumentException | StringIndexOutOfBoundsException e) {
            call.reject("Cor inválida");
            return;
        }
        getBridge().executeOnMainThread(() -> {
            getActivity().getWindow().getDecorView().setBackgroundColor(color);
            call.resolve();
        });
    }
}
