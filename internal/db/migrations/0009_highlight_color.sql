-- The highlighter's colour, for highlights lifted off a marked page (Chol, Stage 8): yellow, green,
-- blue, pink, orange or purple. '' for those made by hand or imported, which have none.

ALTER TABLE highlights ADD COLUMN color TEXT NOT NULL DEFAULT '';
