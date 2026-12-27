# AI arızalarının üretilmesi

Type: grilling
Status: open
Blocked by: 03

## Question

AI arızaları para harcamadan ve gerçek kod yolundan geçerek nasıl üretilir?

- Test modundaki `llm.Mock` gerçek istemciyi atlar; testler ise sahte Claude sunucusu kullanıyor (`backend/internal/test/testkit/claude.go`). Koşu hangisini kullanır?
- Hangi arızalar anlamlı: zaman aşımı, 429, 529, yarıda kesilen akış, bozuk çıktı, biten bütçe, yazarken ölen worker?
- Canlı modda koşu gerçek AI çağırır mı? Öneri: hiçbir koşu para harcamaz.
- D27'nin sözü nasıl gösterilir: AI en fazla bir kez daha çağrılır.
