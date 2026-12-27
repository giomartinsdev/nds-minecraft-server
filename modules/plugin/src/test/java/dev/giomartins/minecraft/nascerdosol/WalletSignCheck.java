package dev.giomartins.minecraft.nascerdosol;

import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.concurrent.atomic.AtomicReference;

/**
 * Self-check for the SIGN of a wallet movement. No framework, no server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.WalletSignCheck
 * </pre>
 *
 * <p>What is at risk: {@code POST /v1/wallets/adjust} takes a SIGNED amount —
 * positive credits, negative charges. The first version of {@code /craude}
 * passed the cost as-is, so asking a question CREDITED five coins instead of
 * charging them. Measured on 2026-12-09 against the dev API: the wallet went
 * 5 → 10 → 15 on two questions, and the log recorded {@code "amount":5} with
 * {@code "reason":"craude"}.
 *
 * <p>Nothing in the compiler catches that, and a balance of five is not a
 * number anyone notices going up. So the check pins the wire format: the
 * charge call must send a negative amount and the refund must send a positive
 * one, whatever the plugin does with the number before sending it.
 */
public final class WalletSignCheck {

    public static void main(String[] args) throws Exception {
        HttpServer server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        AtomicReference<String> lastBody = new AtomicReference<>();
        server.createContext("/v1/wallets/adjust", exchange -> {
            lastBody.set(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
            byte[] answer = "{\"ok\":true,\"balance\":0}".getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().add("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, answer.length);
            exchange.getResponseBody().write(answer);
            exchange.close();
        });
        server.start();
        try {
            ApiClient api = new ApiClient(settings(server.getAddress().getPort()));
            Dto.Player player = new Dto.Player("6f06a328-65f4-379f-ad23-7bec38b189b8", "nds-agent");

            api.charge(player, 5, "craude").join();
            amount(lastBody.get(), -5, "charge");

            api.refund(player, 5, "craude-falhou").join();
            amount(lastBody.get(), 5, "refund");

            // The primitive keeps its meaning: a positive adjust credits.
            api.adjust(player, 5, "primitivo").join();
            amount(lastBody.get(), 5, "adjust positivo");

            System.out.println("ok: charge envia -5, refund envia +5, adjust positivo envia +5");
        } finally {
            server.stop(0);
        }
    }

    private static void amount(String body, long want, String what) {
        JsonObject json = JsonParser.parseString(body).getAsJsonObject();
        long got = json.get("amount").getAsLong();
        if (got != want) {
            throw new AssertionError(what + ": esperava amount " + want + ", veio " + got
                    + " — corpo: " + body);
        }
        if (!"nds-agent".equals(json.get("name").getAsString())) {
            throw new AssertionError(what + ": nome do jogador não foi enviado — corpo: " + body);
        }
    }

    private static PluginSettings settings(int port) {
        return new PluginSettings(
                "http://127.0.0.1:" + port, "chave-de-teste", 5,
                "nds", "&cindisponível", "&csem permissão",
                false, "&eloja fechada", false, "&6saldo", 0,
                1.0, 0, 16,
                5, true,
                5, 12,
                new NpcConfig("contracts", "contracts_npc_v1", "contracts",
                        false, "world", 0.0, 64.0, 0.0, 0f, 0f, "&e&lContratos"),
                new NpcConfig("guilds", "guilds_npc_v1", "guilds",
                        false, "world", 0.0, 64.0, 0.0, 0f, 0f, "&e&lGuildas"),
                new NpcConfig("professions", "professions_npc_v1", "professions",
                        false, "world", 0.0, 64.0, 0.0, 0f, 0f, "&b&lProfissões"),
                new NpcConfig("pets", "pets_npc_v1", "pets",
                        false, "world", 0.0, 64.0, 0.0, 0f, 0f, "&a&lPets"),
                List.of(),
                false, "world", -13.0, 67.0, 319.0, 0f, 0f);
    }
}
