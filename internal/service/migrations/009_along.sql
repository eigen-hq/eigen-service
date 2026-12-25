-- What goes along with answers on a topic: the return form, the manual.
ALTER TABLE topic ADD COLUMN files TEXT NOT NULL DEFAULT '[]';
