import { expect, test } from "@playwright/test";
import { mockApi, reply, signIn } from "./mock-api";

const siteKey = (id: string, name: string, extra: Record<string, unknown> = {}) => ({
  id, name, description: "", key_prefix: `kse_site_${id}`, status: "ACTIVE",
  created_at: "2026-12-07T04:00:00Z", created_by: "admin", revoked_at: null, revoked_by: null, ...extra,
});

test.describe("ключи сайтов", () => {
  test.beforeEach(async ({ page }) => signIn(page, "ADMIN"));

  test("выпуск ключа: проверка полей, ключ показан один раз, список обновлён", async ({ page }) => {
    const keys = [siteKey("a1", "kse.kg")];
    const sent = await mockApi(page, {
      "GET /api/v1/admin/site-keys": () => ({ site_keys: keys }),
      "POST /api/v1/admin/site-keys": request => {
        const body = request.postDataJSON();
        keys.push(siteKey("b2", body.name, { description: body.description }));
        return reply({ status: 201, body: { site_key: keys.at(-1), key: "kse_site_b2-full-secret-key" } });
      },
    });
    await page.goto("/site-keys");
    const table = page.getByRole("region", { name: "Данные: Ключи сайтов" });
    await expect(table.getByRole("row")).toHaveCount(2);

    await page.getByRole("button", { name: "Выпустить ключ" }).click();
    const dialog = page.getByRole("dialog", { name: "Выпустить ключ сайта" });
    await expect(dialog.getByLabel("Сайт")).toBeFocused();
    await dialog.getByRole("button", { name: "Выпустить" }).click();
    await expect(dialog.getByText("Укажите название сайта")).toBeVisible();

    await dialog.getByLabel("Сайт").fill("  partner.kg ");
    await dialog.getByLabel("Описание").fill("Сайт партнёра");
    await dialog.getByRole("button", { name: "Выпустить" }).click();
    const issued = page.getByRole("dialog", { name: "Ключ выпущен" });
    await expect(issued).toContainText("kse_site_b2-full-secret-key");
    await expect(issued).toContainText("только один раз");
    expect(sent.find(r => r.method === "POST" && r.path === "/api/v1/admin/site-keys")?.body).toEqual({ name: "partner.kg", description: "Сайт партнёра" });
    await issued.getByRole("button", { name: "Закрыть", exact: true }).last().click();
    await expect(table.getByRole("row")).toHaveCount(3);
    await expect(table).toContainText("partner.kg");
    await expect(table).not.toContainText("full-secret-key");
  });

  test("занятое название: ошибка сервера остаётся в форме", async ({ page }) => {
    await mockApi(page, {
      "GET /api/v1/admin/site-keys": () => ({ site_keys: [siteKey("a1", "kse.kg")] }),
      "POST /api/v1/admin/site-keys": () => reply({ status: 409, body: { error: "у этого сайта уже есть действующий ключ: отзовите его или выберите другое название" } }),
    });
    await page.goto("/site-keys");
    await page.getByRole("button", { name: "Выпустить ключ" }).click();
    const dialog = page.getByRole("dialog", { name: "Выпустить ключ сайта" });
    await dialog.getByLabel("Сайт").fill("kse.kg");
    await dialog.getByRole("button", { name: "Выпустить" }).click();
    await expect(dialog.getByRole("alert")).toContainText("уже есть действующий ключ");
  });

  test("отзыв ключа спрашивает подтверждение и описывает последствия", async ({ page }) => {
    const keys = [siteKey("a1", "kse.kg")];
    const sent = await mockApi(page, {
      "GET /api/v1/admin/site-keys": () => ({ site_keys: keys }),
      "POST /api/v1/admin/site-keys/a1/revoke": () => {
        keys[0] = { ...keys[0], status: "REVOKED", revoked_at: "2026-12-07T05:00:00Z", revoked_by: "admin" };
        return { site_key: keys[0] };
      },
    });
    await page.goto("/site-keys");
    await page.getByRole("button", { name: "Отозвать" }).click();
    const confirm = page.getByRole("dialog", { name: "Отозвать ключ сайта «kse.kg»?" });
    await expect(confirm).toContainText("401");
    await confirm.getByRole("button", { name: "Отмена" }).click();
    expect(sent.some(r => r.path.endsWith("/revoke"))).toBe(false);

    await page.getByRole("button", { name: "Отозвать" }).click();
    await page.getByRole("dialog", { name: "Отозвать ключ сайта «kse.kg»?" }).getByRole("button", { name: /Отозвать/ }).click();
    await expect(page.getByText("Ключ сайта «kse.kg» отозван")).toBeVisible();
    expect(sent.filter(r => r.method === "POST" && r.path === "/api/v1/admin/site-keys/a1/revoke")).toHaveLength(1);
    await expect(page.getByRole("region", { name: "Данные: Ключи сайтов" }).getByRole("button", { name: "Отозвать" })).toHaveCount(0);
  });
});
