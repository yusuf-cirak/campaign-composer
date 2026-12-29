// Go writes the answers and reads the requests in its own test, so both sides agree on the shape.
// A glob and not an import: the production build has no backend folder beside it.
const byName = (files: Record<string, unknown>) =>
  Object.fromEntries(
    Object.entries(files).map(([path, body]) => [path.split('/').at(-1)!.replace('.json', ''), body]),
  )

export const answers = byName(
  import.meta.glob('../../../backend/internal/contract/testdata/scenario/responses/*.json', {
    eager: true,
    import: 'default',
  }),
)
export const requests = byName(
  import.meta.glob('../../../backend/internal/contract/testdata/scenario/requests/*.json', {
    eager: true,
    import: 'default',
  }),
)
